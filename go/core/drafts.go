package core

// Emails being written: new ones, replies and forwards. A draft is saved as
// it is typed, so nothing is lost if the app closes.

import (
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"

	"scritto/mailmessage"
)

// NewDraft is what a draft starts as: Type is "new", "reply", "forward" or "mailto".
type NewDraft struct {
	Type       string `json:"type"`
	MessageID  string `json:"messageId"`
	ToEveryone bool   `json:"toEveryone"`
	// Link is a mailto: link another app opened, such as "mailto:anna@example.com?subject=Hi".
	Link string `json:"link"`
}

type DraftScreen struct {
	DraftID         string         `json:"draftId"`
	SenderAddressID string         `json:"senderAddressId"`
	SenderChoices   []SenderChoice `json:"senderChoices"`
	// To is "Anna Ferri <anna@example.com>, marco@example.net".
	To      string `json:"to"`
	Cc      string `json:"cc"`
	Bcc     string `json:"bcc"`
	Subject string `json:"subject"`
	Body    string `json:"body"`
	// BodyHTML is the styled version of the body, or empty for plain text.
	BodyHTML string `json:"bodyHtml"`
	// Below is a reply's signature and quote, at the end of its body after a line
	// break; empty for other emails.
	Below string `json:"below"`
	// ReplyingToConversationID is the conversation of the email it answers, or empty.
	ReplyingToConversationID string            `json:"replyingToConversationId"`
	Attachments              []DraftAttachment `json:"attachments"`
	// FollowUpAfterDays: remind the person when nobody replied after this many days; 0 never.
	FollowUpAfterDays int `json:"followUpAfterDays"`
	// SendProblem is why the last try to send it failed.
	SendProblem string `json:"sendProblem"`
}

type SenderChoice struct {
	SenderAddressID string `json:"senderAddressId"`
	// Label is "Lorenzo <lorenzo@example.com>".
	Label string `json:"label"`
}

type DraftAttachment struct {
	AttachmentID string `json:"attachmentId"`
	FileName     string `json:"fileName"`
	// SizeLabel is "240 KB".
	SizeLabel string `json:"sizeLabel"`
}

// DraftChanges are what the composer saves as the person types.
type DraftChanges struct {
	SenderAddressID   string `json:"senderAddressId"`
	To                string `json:"to"`
	Cc                string `json:"cc"`
	Bcc               string `json:"bcc"`
	Subject           string `json:"subject"`
	Body              string `json:"body"`
	FollowUpAfterDays int    `json:"followUpAfterDays"`
}

// startDraft starts a draft and returns its id. Replies and forwards are sent from the
// address the original was sent to, and quote it below the signature.
func startDraft(runner sqlRunner, vaultFolder string, newDraft NewDraft, now time.Time) (string, error) {
	switch newDraft.Type {
	case "new":
		return startNewEmail(runner)
	case "reply":
		return startReply(runner, vaultFolder, newDraft.MessageID, newDraft.ToEveryone, now)
	case "forward":
		return startForward(runner, vaultFolder, newDraft.MessageID, now)
	case "mailto":
		return startFromMailtoLink(runner, newDraft.Link)
	}
	return "", fmt.Errorf("unknown draft %q", newDraft.Type)
}

// startNewEmail starts an email from the first account's own address.
func startNewEmail(runner sqlRunner) (string, error) {
	senderAddressID, err := firstAccountAddress(runner)
	if err != nil {
		return "", err
	}
	return insertDraft(runner, draftToInsert{senderAddressID: senderAddressID})
}

// startFromMailtoLink takes the recipients, subject and text from the link (RFC 6068). A Bcc in
// the link is left out, so a link can't add a hidden recipient.
func startFromMailtoLink(runner sqlRunner, link string) (string, error) {
	parsed, err := url.Parse(strings.TrimSpace(link))
	if err != nil || !strings.EqualFold(parsed.Scheme, "mailto") {
		return "", errors.New("This isn't an email link.")
	}
	query, _ := url.ParseQuery(parsed.RawQuery)
	field := func(name string) []string {
		var values []string
		for key, keyValues := range query {
			if strings.EqualFold(key, name) {
				values = append(values, keyValues...)
			}
		}
		return values
	}
	path := parsed.Opaque
	if decoded, err := url.PathUnescape(path); err == nil {
		path = decoded
	}
	var to []string
	for _, address := range append([]string{path}, field("to")...) {
		if strings.TrimSpace(address) != "" {
			to = append(to, address)
		}
	}
	senderAddressID, err := firstAccountAddress(runner)
	if err != nil {
		return "", err
	}
	return insertDraft(runner, draftToInsert{
		senderAddressID: senderAddressID,
		to:              strings.Join(to, ", "),
		cc:              strings.Join(field("cc"), ", "),
		subject:         strings.Join(field("subject"), " "),
		text:            strings.Join(field("body"), "\n"),
	})
}

func firstAccountAddress(runner sqlRunner) (string, error) {
	var accountID string
	err := runner.QueryRow("SELECT id FROM accounts WHERE archived_at IS NULL ORDER BY created_at LIMIT 1").Scan(&accountID)
	return accountID, err
}

func startReply(runner sqlRunner, vaultFolder string, messageID string, toEveryone bool, now time.Time) (string, error) {
	original, err := parseSavedMessage(runner, vaultFolder, messageID)
	if err != nil {
		return "", err
	}
	var cc []mailmessage.Address
	if toEveryone {
		myAddresses, err := queryStrings(runner, "SELECT lower(email_address) FROM sender_addresses")
		if err != nil {
			return "", err
		}
		for _, person := range append(peopleIn(original.To()), peopleIn(original.Cc())...) {
			if !slices.Contains(myAddresses, strings.ToLower(person.Address)) {
				cc = append(cc, person)
			}
		}
	}
	senderAddressID, err := senderAddressTheOriginalWentTo(runner, messageID)
	if err != nil {
		return "", err
	}
	replyTo := original.ReplyTo()
	if replyTo == nil {
		replyTo = original.From()
	}
	subject, _ := original.Subject()
	return insertDraft(runner, draftToInsert{
		senderAddressID:     senderAddressID,
		to:                  addressList(peopleIn(replyTo)),
		cc:                  addressList(cc),
		subject:             replySubject(subject),
		quote:               quotedReply(original, now),
		replyingToMessageID: &messageID,
	})
}

// startForward forwards a message; the original's attachments go along.
func startForward(runner sqlRunner, vaultFolder string, messageID string, now time.Time) (string, error) {
	original, err := parseSavedMessage(runner, vaultFolder, messageID)
	if err != nil {
		return "", err
	}
	senderAddressID, err := senderAddressTheOriginalWentTo(runner, messageID)
	if err != nil {
		return "", err
	}
	subject, _ := original.Subject()
	draftID, err := insertDraft(runner, draftToInsert{
		senderAddressID: senderAddressID,
		subject:         forwardSubject(subject),
		quote:           forwardedMessage(original, now),
	})
	if err != nil {
		return "", err
	}
	for _, attachment := range original.Attachments() {
		contentType := "application/octet-stream"
		if attachment.ContentType.Type != "" {
			subtype := attachment.ContentType.Subtype
			if subtype == "" {
				subtype = "octet-stream"
			}
			contentType = attachment.ContentType.Type + "/" + subtype
		}
		if err := addDraftAttachment(runner, draftID, attachmentNameOrDefault(attachment), contentType, attachment.Contents); err != nil {
			return "", err
		}
	}
	return draftID, nil
}

type draftToInsert struct {
	senderAddressID string
	to              string
	cc              string
	subject         string
	// text is what the person writes, above the signature.
	text string
	// quote is the replied or forwarded message, under the signature.
	quote               string
	replyingToMessageID *string
}

func insertDraft(runner sqlRunner, draft draftToInsert) (string, error) {
	draftID := newUlid()
	senderAddress, err := readSenderAddress(runner, draft.senderAddressID)
	if err != nil {
		return "", err
	}
	body := bodyWithSignature(draft.text, senderAddress.Signature, draft.quote)
	// A reply's body is what is written, a line break, then its signature and quote.
	below := ""
	if draft.replyingToMessageID != nil {
		below = bodyWithSignature("", senderAddress.Signature, draft.quote)[1:]
	}
	_, err = runner.Exec(`INSERT INTO drafts (id, sender_address_id, to_addresses, cc_addresses, subject, body,
                             replying_to_message_id, below, updated_at)
         VALUES (?1, ?2, ?3, ?4, ?5, ?6, ?7, ?8, unixepoch())`,
		draftID, draft.senderAddressID, draft.to, draft.cc, draft.subject, body, draft.replyingToMessageID, below)
	return draftID, err
}

func readDraftScreen(runner sqlRunner, draftID string) (*DraftScreen, error) {
	draft := DraftScreen{DraftID: draftID}
	found, err := queryOptional(runner, `SELECT sender_address_id, to_addresses, cc_addresses, bcc_addresses, subject, body,
                    follow_up_after_days, send_problem, body_html,
                    coalesce((SELECT conversation_id FROM messages WHERE messages.id = replying_to_message_id), ''),
                    below
             FROM drafts WHERE id = ?1`, []any{draftID},
		&draft.SenderAddressID, &draft.To, &draft.Cc, &draft.Bcc, &draft.Subject, &draft.Body, &draft.FollowUpAfterDays,
		&draft.SendProblem, &draft.BodyHTML, &draft.ReplyingToConversationID, &draft.Below)
	if err != nil || !found {
		return nil, err
	}
	if draft.SenderChoices, err = senderChoices(runner); err != nil {
		return nil, err
	}
	draft.Attachments, err = queryAll(runner, func(rows *sql.Rows) (DraftAttachment, error) {
		var attachment DraftAttachment
		var size int64
		err := rows.Scan(&attachment.AttachmentID, &attachment.FileName, &size)
		attachment.SizeLabel = sizeLabel(size)
		return attachment, err
	}, "SELECT id, file_name, length(content) FROM draft_attachments WHERE draft_id = ?1 ORDER BY id", draftID)
	if err != nil {
		return nil, err
	}
	return &draft, nil
}

// saveDraft saves what was typed. Choosing another sender address swaps the signature.
func saveDraft(runner sqlRunner, draftID string, changes DraftChanges) error {
	var senderAddressBefore string
	if err := runner.QueryRow("SELECT sender_address_id FROM drafts WHERE id = ?1", draftID).Scan(&senderAddressBefore); err != nil {
		return err
	}
	body := changes.Body
	if senderAddressBefore != changes.SenderAddressID {
		before, err := readSenderAddress(runner, senderAddressBefore)
		if err != nil {
			return err
		}
		after, err := readSenderAddress(runner, changes.SenderAddressID)
		if err != nil {
			return err
		}
		if before.Signature != "" {
			body = strings.Replace(body, before.Signature, after.Signature, 1)
			if _, err := runner.Exec("UPDATE drafts SET below = replace(below, ?2, ?3) WHERE id = ?1",
				draftID, before.Signature, after.Signature); err != nil {
				return err
			}
		}
	}
	_, err := runner.Exec(`UPDATE drafts SET sender_address_id = ?2, to_addresses = ?3, cc_addresses = ?4, bcc_addresses = ?5,
                           subject = ?6, body = ?7, follow_up_after_days = ?8, updated_at = unixepoch()
         WHERE id = ?1`, draftID, changes.SenderAddressID, changes.To, changes.Cc, changes.Bcc, changes.Subject, body,
		changes.FollowUpAfterDays)
	return err
}

func addDraftAttachment(runner sqlRunner, draftID string, fileName string, contentType string, content []byte) error {
	_, err := runner.Exec("INSERT INTO draft_attachments (id, draft_id, file_name, content_type, content) VALUES (?1, ?2, ?3, ?4, ?5)",
		newUlid(), draftID, fileName, contentType, content)
	return err
}

func removeDraftAttachment(runner sqlRunner, attachmentID string) error {
	_, err := runner.Exec("DELETE FROM draft_attachments WHERE id = ?1", attachmentID)
	return err
}

func discardDraft(runner sqlRunner, draftID string) error {
	_, err := runner.Exec("DELETE FROM drafts WHERE id = ?1", draftID)
	return err
}

// bodyWithSignature puts the new text above the signature, the quoted message below it.
func bodyWithSignature(text string, signature string, quote string) string {
	body := text + "\n\n"
	if signature != "" {
		body += signature + "\n\n"
	}
	return body + quote
}

func quotedReply(original *mailmessage.Message, now time.Time) string {
	sender := ""
	if from := peopleIn(original.From()); len(from) > 0 {
		sender = from[0].Name
		if sender == "" {
			sender = from[0].Address
		}
	}
	bodyText, _ := original.BodyText(0)
	var quoted strings.Builder
	for _, line := range textLines(bodyText) {
		quoted.WriteString("> " + line + "\n")
	}
	return fmt.Sprintf("On %s, %s wrote:\n%s", sentLabel(original, now), sender, quoted.String())
}

func forwardedMessage(original *mailmessage.Message, now time.Time) string {
	subject, _ := original.Subject()
	bodyText, _ := original.BodyText(0)
	return fmt.Sprintf("---------- Forwarded message ----------\nFrom: %s\nDate: %s\nSubject: %s\nTo: %s\n\n%s",
		addressList(peopleIn(original.From())), sentLabel(original, now), subject, addressList(peopleIn(original.To())), bodyText)
}

func sentLabel(original *mailmessage.Message, now time.Time) string {
	var sentAt int64
	if date, found := original.Date(); found {
		sentAt = date.Unix()
	}
	return fullTimeLabel(sentAt, now)
}

// peopleIn are the addresses that have an address.
func peopleIn(addresses []mailmessage.Address) []mailmessage.Address {
	return keepRows(addresses, func(person mailmessage.Address) bool { return person.Address != "" })
}

// addressList is "Anna Ferri <anna@example.com>, marco@example.net".
func addressList(people []mailmessage.Address) string {
	var written []string
	for _, person := range people {
		switch {
		case person.Name == "":
			written = append(written, person.Address)
		case strings.ContainsAny(person.Name, `,;"`):
			written = append(written, `"`+strings.ReplaceAll(person.Name, `"`, "")+`" <`+person.Address+">")
		default:
			written = append(written, person.Name+" <"+person.Address+">")
		}
	}
	return strings.Join(written, ", ")
}

// senderChoices are every address the person can send from, each account's own first.
func senderChoices(runner sqlRunner) ([]SenderChoice, error) {
	return queryAll(runner, func(rows *sql.Rows) (SenderChoice, error) {
		var choice SenderChoice
		var displayName, emailAddress string
		err := rows.Scan(&choice.SenderAddressID, &displayName, &emailAddress)
		choice.Label = emailAddress
		if displayName != "" {
			choice.Label = displayName + " <" + emailAddress + ">"
		}
		return choice, err
	}, `SELECT id, display_name, email_address FROM sender_addresses
         ORDER BY (SELECT created_at FROM accounts WHERE accounts.id = account_id), id != account_id, email_address`)
}

// ReplySenders are who a quick reply to the message goes out from, before there is a draft:
// the address the message was sent to, and the others to pick from.
type ReplySenders struct {
	SenderAddressID string         `json:"senderAddressId"`
	SenderChoices   []SenderChoice `json:"senderChoices"`
	// Below is the signature and quote a reply would have below its text.
	Below string `json:"below"`
}

func readReplySenders(runner sqlRunner, vaultFolder string, messageID string, now time.Time) (ReplySenders, error) {
	var senders ReplySenders
	var err error
	if senders.SenderAddressID, err = senderAddressTheOriginalWentTo(runner, messageID); err != nil {
		return senders, err
	}
	senderAddress, err := readSenderAddress(runner, senders.SenderAddressID)
	if err != nil {
		return senders, err
	}
	// Shown before the reply is started, so an email that can't be read quotes nothing.
	quote := ""
	if original, err := parseSavedMessage(runner, vaultFolder, messageID); err == nil {
		quote = quotedReply(original, now)
	}
	senders.Below = bodyWithSignature("", senderAddress.Signature, quote)[1:]
	senders.SenderChoices, err = senderChoices(runner)
	return senders, err
}

// saveDraftHTML saves the styled version of the draft, sent along with its plain text.
func saveDraftHTML(runner sqlRunner, draftID string, html string) error {
	_, err := runner.Exec("UPDATE drafts SET body_html = ?2, updated_at = unixepoch() WHERE id = ?1", draftID, html)
	return err
}

func senderAddressTheOriginalWentTo(runner sqlRunner, messageID string) (string, error) {
	var senderAddressID string
	err := runner.QueryRow(`SELECT coalesce(
             (SELECT sender_addresses.id FROM sender_addresses
              WHERE sender_addresses.account_id = messages.account_id
                AND instr(messages.recipient_addresses, ' ' || lower(sender_addresses.email_address) || ' ')
              ORDER BY sender_addresses.id != sender_addresses.account_id DESC LIMIT 1),
             messages.account_id)
         FROM messages WHERE id = ?1`, messageID).Scan(&senderAddressID)
	return senderAddressID, err
}

func sizeLabel(bytes int64) string {
	switch {
	case bytes < 1_000:
		return fmt.Sprintf("%d bytes", bytes)
	case bytes < 1_000_000:
		return fmt.Sprintf("%d KB", bytes/1_000)
	}
	return fmt.Sprintf("%.1f MB", float64(bytes)/1_000_000)
}
