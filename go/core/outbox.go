package core

// Sending: a draft whose Send was pressed waits in the outbox until its
// send_at, so Undo can still take it back. Then it is sent with SMTP and a
// copy is kept in Sent.

import (
	"context"
	"crypto/tls"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"net/mail"
	"net/smtp"
	"strconv"
	"strings"
	"time"

	"scritto/mailmessage"
)

const smtpTimeout = 30 * time.Second

// SignIn is how Scritto signs in to a mail server: a password, or an access token from a browser sign-in.
type SignIn struct {
	Secret        string
	IsAccessToken bool
}

type EmailToSend struct {
	DraftID           string
	AccountID         string
	Email             mailmessage.OutgoingEmail
	FollowUpAfterDays int
}

// draftsDueToSend are the drafts whose Send was pressed and whose wait for Undo is over.
func draftsDueToSend(runner sqlRunner, now time.Time) ([]string, error) {
	return queryStrings(runner, "SELECT id FROM drafts WHERE send_at <= ?1 AND sending_since IS NULL ORDER BY send_at", now.Unix())
}

// nextSendAt is when the next email in the outbox is due, in Unix seconds.
func nextSendAt(runner sqlRunner) (*int64, error) {
	var next sql.NullInt64
	if err := runner.QueryRow("SELECT min(send_at) FROM drafts WHERE sending_since IS NULL").Scan(&next); err != nil || !next.Valid {
		return nil, err
	}
	return &next.Int64, nil
}

const mayHaveBeenSent = "This may have been sent. Check Sent before sending it again."

// claimDraftToSend marks the draft as being sent, so it goes out at most once, and Undo can't
// take it back any more. False when Undo took it out of the outbox first, or it is already being sent.
func claimDraftToSend(database *sql.DB, draftID string, now time.Time) (bool, error) {
	isClaimed := false
	err := inTransaction(database, func(transaction *sql.Tx) error {
		claim, err := transaction.Exec("UPDATE drafts SET sending_since = ?2 WHERE id = ?1 AND send_at IS NOT NULL AND sending_since IS NULL",
			draftID, now.Unix())
		if err != nil {
			return err
		}
		claimedRows, err := claim.RowsAffected()
		if err != nil || claimedRows == 0 {
			return err
		}
		isClaimed = true
		_, err = transaction.Exec("UPDATE pending_changes SET can_be_undone = 0 WHERE target = ?1 AND change_kind = ?2", draftID, string(SetSendAt))
		return err
	})
	return isClaimed, err
}

// markDraftsStillBeingSent: a draft still being sent when Scritto starts may have reached the
// server before Scritto stopped, so it isn't sent again by itself.
func markDraftsStillBeingSent(runner sqlRunner) error {
	_, err := runner.Exec("UPDATE drafts SET send_at = NULL, sending_since = NULL, send_problem = ?1 WHERE sending_since IS NOT NULL",
		mayHaveBeenSent)
	return err
}

func buildEmail(runner sqlRunner, vaultFolder string, draftID string, now time.Time) (EmailToSend, error) {
	toSend := EmailToSend{DraftID: draftID}
	var senderAddressID, to, cc, bcc, subject, body, bodyHTML, calendarReply string
	var replyingToMessageID sql.NullString
	err := runner.QueryRow(`SELECT sender_address_id, to_addresses, cc_addresses, bcc_addresses, subject, body,
                replying_to_message_id, follow_up_after_days, body_html, calendar_reply
         FROM drafts WHERE id = ?1`, draftID).Scan(&senderAddressID, &to, &cc, &bcc, &subject, &body,
		&replyingToMessageID, &toSend.FollowUpAfterDays, &bodyHTML, &calendarReply)
	if err != nil {
		return toSend, err
	}
	sender, err := readSenderAddress(runner, senderAddressID)
	if err != nil {
		return toSend, err
	}
	if err := runner.QueryRow("SELECT account_id FROM sender_addresses WHERE id = ?1", senderAddressID).Scan(&toSend.AccountID); err != nil {
		return toSend, err
	}
	if _, err := mail.ParseAddress(sender.EmailAddress); err != nil {
		return toSend, fmt.Errorf("%s isn't a valid address.", sender.EmailAddress)
	}
	domain := sender.EmailAddress[strings.LastIndex(sender.EmailAddress, "@")+1:]
	email := mailmessage.OutgoingEmail{
		From:      mailmessage.Address{Name: sender.DisplayName, Address: sender.EmailAddress},
		Subject:   subject,
		Date:      time.Unix(now.Unix(), 0),
		MessageID: "<" + strings.ToLower(newUlid()) + "@" + domain + ">",
	}
	if email.To, email.Cc, email.Bcc, err = recipientsOf(to, cc, bcc); err != nil {
		return toSend, err
	}
	if replyingToMessageID.Valid {
		originalRaw, err := readRawMessage(runner, vaultFolder, replyingToMessageID.String)
		if err != nil {
			return toSend, err
		}
		if original, isParsed := mailmessage.Parse(originalRaw); isParsed && original.MessageID() != "" {
			var references []string
			for _, id := range original.References() {
				references = append(references, "<"+id+">")
			}
			references = append(references, "<"+original.MessageID()+">")
			email.InReplyTo = "<" + original.MessageID() + ">"
			email.References = strings.Join(references, " ")
		}
	}

	attachments, err := queryAll(runner, func(rows *sql.Rows) (mailmessage.OutgoingPart, error) {
		var attachment mailmessage.OutgoingPart
		return attachment, rows.Scan(&attachment.FileName, &attachment.ContentType, &attachment.Body)
	}, "SELECT file_name, content_type, content FROM draft_attachments WHERE draft_id = ?1 ORDER BY id", draftID)
	if err != nil {
		return toSend, err
	}
	// A styled reply goes out as both, so every app shows one of them.
	text := mailmessage.PlainText(body)
	if bodyHTML != "" {
		text = styledBody(body, bodyHTML, domain)
	}
	if calendarReply != "" {
		reply := mailmessage.OutgoingPart{ContentType: "text/calendar; method=REPLY", Body: []byte(calendarReply)}
		text = mailmessage.OutgoingPart{Multipart: "alternative", Parts: []mailmessage.OutgoingPart{text, reply}}
	}
	if len(attachments) == 0 {
		email.Body = text
	} else {
		email.Body = mailmessage.OutgoingPart{Multipart: "mixed", Parts: append([]mailmessage.OutgoingPart{text}, attachments...)}
	}
	toSend.Email = email
	return toSend, nil
}

// styledBody is the plain text and the HTML side by side. Pictures put in the text (as
// data: URIs, which many apps refuse to show) go along as inline parts the
// HTML names by Content-ID.
func styledBody(text string, html string, domain string) mailmessage.OutgoingPart {
	html, pictures := picturesAsParts(html, domain)
	plain := mailmessage.PlainText(text)
	if len(pictures) == 0 {
		return mailmessage.OutgoingPart{Multipart: "alternative", Parts: []mailmessage.OutgoingPart{plain, mailmessage.HTMLText(html)}}
	}
	related := mailmessage.OutgoingPart{Multipart: "related", Parts: append([]mailmessage.OutgoingPart{mailmessage.HTMLText(html)}, pictures...)}
	return mailmessage.OutgoingPart{Multipart: "alternative", Parts: []mailmessage.OutgoingPart{plain, related}}
}

// picturesAsParts turns each src="data:image/...;base64,..." in the HTML into a cid:
// link, and returns the pictures it took out.
func picturesAsParts(html string, domain string) (string, []mailmessage.OutgoingPart) {
	const start = `src="data:`
	var pictures []mailmessage.OutgoingPart
	var result strings.Builder
	rest := html
	for {
		startIndex := strings.Index(rest, start)
		if startIndex == -1 {
			break
		}
		after := rest[startIndex+len(start):]
		end := strings.IndexByte(after, '"')
		if end == -1 {
			break
		}
		address := after[:end]
		contentType, data, isBase64 := strings.Cut(address, ";base64,")
		picture, decodeErr := base64.StdEncoding.DecodeString(strings.TrimSpace(data))
		if isBase64 && decodeErr == nil && strings.HasPrefix(contentType, "image/") {
			contentID := strings.ToLower(newUlid()) + "@" + domain
			result.WriteString(rest[:startIndex])
			result.WriteString(`src="cid:` + contentID + `"`)
			pictures = append(pictures, mailmessage.OutgoingPart{ContentType: contentType, Body: picture, ContentID: contentID})
		} else {
			result.WriteString(rest[:startIndex+len(start)+end+1])
		}
		rest = after[end+1:]
	}
	result.WriteString(rest)
	return result.String(), pictures
}

// checkRecipientsOfDraft finds a wrong address while the composer is still open.
func checkRecipientsOfDraft(runner sqlRunner, draftID string) error {
	var to, cc, bcc string
	if err := runner.QueryRow("SELECT to_addresses, cc_addresses, bcc_addresses FROM drafts WHERE id = ?1", draftID).Scan(&to, &cc, &bcc); err != nil {
		return err
	}
	_, _, _, err := recipientsOf(to, cc, bcc)
	return err
}

func recipientsOf(to string, cc string, bcc string) (toPeople, ccPeople, bccPeople []mailmessage.Address, err error) {
	if toPeople, err = peopleToSendTo(to); err != nil {
		return
	}
	if ccPeople, err = peopleToSendTo(cc); err != nil {
		return
	}
	if bccPeople, err = peopleToSendTo(bcc); err != nil {
		return
	}
	if len(toPeople) == 0 && len(ccPeople) == 0 && len(bccPeople) == 0 {
		err = errors.New("Add someone to send it to.")
	}
	return
}

// peopleToSendTo reads "Anna <anna@example.com>, marco@example.net" as separate people.
func peopleToSendTo(addresses string) ([]mailmessage.Address, error) {
	trimmed := strings.TrimRight(strings.TrimSpace(addresses), ",")
	if strings.TrimSpace(trimmed) == "" {
		return nil, nil
	}
	parsed, err := mail.ParseAddressList(trimmed)
	if err != nil {
		return nil, fmt.Errorf("Check the addresses: %s", addresses)
	}
	var people []mailmessage.Address
	for _, person := range parsed {
		people = append(people, mailmessage.Address{Name: person.Name, Address: person.Address})
	}
	return people, nil
}

// sendWithSMTP sends the email through the account's SMTP server.
func sendWithSMTP(ctx context.Context, server MailServer, signIn SignIn, email mailmessage.OutgoingEmail) error {
	failed := func(err error) error { return fmt.Errorf("%s didn't send it: %v", server.SMTPHost, err) }
	ctx, cancel := context.WithTimeout(ctx, smtpTimeout)
	defer cancel()
	client, err := openSMTP(ctx, server, signIn)
	if err != nil {
		return failed(err)
	}
	defer client.Close()
	if err := client.Mail(email.From.Address); err != nil {
		return failed(err)
	}
	for _, recipient := range email.EnvelopeRecipients() {
		if err := client.Rcpt(recipient); err != nil {
			return failed(err)
		}
	}
	writer, err := client.Data()
	if err != nil {
		return failed(err)
	}
	if _, err := writer.Write(email.Formatted()); err != nil {
		return failed(err)
	}
	if err := writer.Close(); err != nil {
		return failed(err)
	}
	return client.Quit()
}

// checkSMTPSignIn signs in to the SMTP server and out again, sending nothing.
func checkSMTPSignIn(ctx context.Context, server MailServer, signIn SignIn) error {
	ctx, cancel := context.WithTimeout(ctx, smtpTimeout)
	defer cancel()
	client, err := openSMTP(ctx, server, signIn)
	if err != nil {
		return err
	}
	defer client.Close()
	return client.Quit()
}

// openSMTP connects and signs in, with TLS from the start on port 465, STARTTLS on other ports. A
// server on this computer (a bridge app, or a test server) gets STARTTLS when it offers it, with the
// certificate it made itself, as the connection never leaves the computer.
func openSMTP(ctx context.Context, server MailServer, signIn SignIn) (*smtp.Client, error) {
	host := server.SMTPHost
	isThisComputer := host == "localhost" || host == "127.0.0.1" || host == "::1"
	address := net.JoinHostPort(host, strconv.Itoa(server.SMTPPort))
	tlsConfig := &tls.Config{ServerName: host, InsecureSkipVerify: isThisComputer}
	dialer := &net.Dialer{}
	var connection net.Conn
	var err error
	if server.SMTPPort == 465 && !isThisComputer {
		connection, err = (&tls.Dialer{NetDialer: dialer, Config: tlsConfig}).DialContext(ctx, "tcp", address)
	} else {
		connection, err = dialer.DialContext(ctx, "tcp", address)
	}
	if err != nil {
		return nil, err
	}
	if deadline, hasDeadline := ctx.Deadline(); hasDeadline {
		connection.SetDeadline(deadline)
	}
	client, err := smtp.NewClient(connection, host)
	if err != nil {
		connection.Close()
		return nil, err
	}
	failed := func(err error) (*smtp.Client, error) {
		client.Close()
		return nil, err
	}
	if err := client.Hello("localhost"); err != nil {
		return failed(err)
	}
	if _, isTLS := connection.(*tls.Conn); !isTLS {
		offersStartTLS, _ := client.Extension("STARTTLS")
		if offersStartTLS {
			if err := client.StartTLS(tlsConfig); err != nil {
				return failed(err)
			}
		} else if !isThisComputer {
			return failed(errors.New("the server doesn't offer STARTTLS"))
		}
	}
	if err := client.Auth(smtpSignIn(client, server.SignInName, signIn)); err != nil {
		return failed(err)
	}
	return client, nil
}

// smtpSignIn picks XOAUTH2 for a token, else PLAIN, or LOGIN when the server only offers that.
func smtpSignIn(client *smtp.Client, userName string, signIn SignIn) smtp.Auth {
	if signIn.IsAccessToken {
		return xoauth2SignIn{userName: userName, accessToken: signIn.Secret}
	}
	_, mechanisms := client.Extension("AUTH")
	offered := strings.Fields(strings.ToUpper(mechanisms))
	offersPlain := len(offered) == 0
	for _, mechanism := range offered {
		offersPlain = offersPlain || mechanism == "PLAIN"
	}
	if !offersPlain {
		return loginSignIn{userName: userName, password: signIn.Secret}
	}
	return plainSignIn{userName: userName, password: signIn.Secret}
}

// plainSignIn is AUTH PLAIN; unlike smtp.PlainAuth it also works with a server on this computer without TLS.
type plainSignIn struct{ userName, password string }

func (signIn plainSignIn) Start(*smtp.ServerInfo) (string, []byte, error) {
	return "PLAIN", []byte("\x00" + signIn.userName + "\x00" + signIn.password), nil
}

func (plainSignIn) Next(_ []byte, more bool) ([]byte, error) {
	if more {
		return nil, errors.New("unexpected server challenge")
	}
	return nil, nil
}

type loginSignIn struct{ userName, password string }

func (loginSignIn) Start(*smtp.ServerInfo) (string, []byte, error) { return "LOGIN", nil, nil }

func (signIn loginSignIn) Next(challenge []byte, more bool) ([]byte, error) {
	if !more {
		return nil, nil
	}
	if strings.Contains(strings.ToLower(string(challenge)), "user") {
		return []byte(signIn.userName), nil
	}
	return []byte(signIn.password), nil
}

type xoauth2SignIn struct{ userName, accessToken string }

func (signIn xoauth2SignIn) Start(*smtp.ServerInfo) (string, []byte, error) {
	return "XOAUTH2", []byte("user=" + signIn.userName + "\x01auth=Bearer " + signIn.accessToken + "\x01\x01"), nil
}

func (xoauth2SignIn) Next(_ []byte, more bool) ([]byte, error) {
	if more {
		// The server explains a refused token; an empty answer ends the exchange.
		return []byte{}, nil
	}
	return nil, nil
}

// keepSentEmail keeps a copy in Sent, brings it back later if asked to follow up, and
// takes the draft out of the outbox. Returns the sent message's id.
func keepSentEmail(runner sqlRunner, vaultFolder string, sent EmailToSend, now time.Time) (string, error) {
	messageID, err := saveNewMessage(runner, vaultFolder, newMessage{
		accountID:  sent.AccountID,
		mailbox:    "sent",
		rawMessage: sent.Email.Formatted(),
		isRead:     true,
	})
	if err != nil {
		return "", err
	}
	if sent.FollowUpAfterDays > 0 {
		dueAt := now.AddDate(0, 0, sent.FollowUpAfterDays)
		if _, err := runner.Exec("INSERT INTO follow_ups (message_id, due_at) VALUES (?1, ?2)", messageID, dueAt.Unix()); err != nil {
			return "", err
		}
	}
	if _, err := runner.Exec("DELETE FROM drafts WHERE id = ?1", sent.DraftID); err != nil {
		return "", err
	}
	return messageID, tickOffTodosForReply(runner, messageID, now)
}

// recordSendProblem: the draft goes back to being a draft, with what went wrong.
func recordSendProblem(runner sqlRunner, draftID string, problem string) error {
	_, err := runner.Exec("UPDATE drafts SET send_at = NULL, sending_since = NULL, send_problem = ?2 WHERE id = ?1", draftID, problem)
	return err
}

// sentFolderToCopyTo is the server folder Sent mail is copied to, unless the provider keeps sent
// mail itself (Gmail, Outlook and Proton Mail do).
func sentFolderToCopyTo(runner sqlRunner, accountID string) (*string, error) {
	var folder string
	found, err := queryOptional(runner, `SELECT server_folders.name FROM server_folders JOIN accounts ON accounts.id = server_folders.account_id
             WHERE account_id = ?1 AND mailbox = 'sent' AND accounts.provider NOT IN ('gmail', 'outlook', 'proton')`,
		[]any{accountID}, &folder)
	if err != nil || !found {
		return nil, err
	}
	return &folder, nil
}
