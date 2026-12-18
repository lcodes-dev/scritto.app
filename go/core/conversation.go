package core

import (
	"archive/zip"
	"bytes"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"

	"scritto/mailmessage"
)

type ConversationScreen struct {
	ConversationID string `json:"conversationId"`
	Subject        string `json:"subject"`
	AccountID      string `json:"accountId"`
	AccountName    string `json:"accountName"`
	AccountColor   string `json:"accountColor"`
	IsUnread       bool   `json:"isUnread"`
	IsInInbox      bool   `json:"isInInbox"`
	// Messages are oldest first, the shown message included.
	Messages     []ConversationMessage `json:"messages"`
	ShownMessage ShownMessage          `json:"shownMessage"`
	// Linked are issues linked to this conversation, and to-dos, events and notes made from it.
	Linked []LinkedItem `json:"linked"`
	// IssuesToLink are open imported issues the person can link to it.
	IssuesToLink []LinkedItem `json:"issuesToLink"`
	// SuggestedReply is a reply Claude Code or Codex drafted, shown in the reply box until used.
	SuggestedReply *SuggestedReply `json:"suggestedReply"`
	// Outgoing are replies whose Send was pressed and that aren't in Sent yet, oldest first:
	// still sending, or not sent because of a problem.
	Outgoing []OutgoingReply `json:"outgoing"`
}

type OutgoingReply struct {
	DraftID    string `json:"draftId"`
	Recipients string `json:"recipients"`
	Preview    string `json:"preview"`
	TimeLabel  string `json:"timeLabel"`
	// Problem is what went wrong; empty while it is still sending.
	Problem string `json:"problem"`
}

type SuggestedReply struct {
	DraftID string `json:"draftId"`
	Text    string `json:"text"`
	// SuggestedBy is "Claude Code".
	SuggestedBy string `json:"suggestedBy"`
}

type ConversationMessage struct {
	MessageID     string `json:"messageId"`
	SenderName    string `json:"senderName"`
	SenderAddress string `json:"senderAddress"`
	Recipients    string `json:"recipients"`
	// Addresses are the sender's and the recipients' addresses, lowercase, for the person filter.
	Addresses       []string `json:"addresses"`
	Preview         string   `json:"preview"`
	TimeLabel       string   `json:"timeLabel"`
	DateLabel       string   `json:"dateLabel"`
	IsUnread        bool     `json:"isUnread"`
	IsShown         bool     `json:"isShown"`
	AttachmentNames []string `json:"attachmentNames"`
	ReceivedAt      int64    `json:"receivedAt"`
}

// MatchesFilter: the email is what a typed filter asks for: from:, to:, is:unread, has:attachment, on:, after: or before:.
func (message ConversationMessage) MatchesFilter(tag FilterTag, now time.Time) bool {
	value := strings.ToLower(tag.Value)
	contains := func(text string) bool { return strings.Contains(strings.ToLower(text), value) }
	switch tag.Key {
	case "from":
		return contains(message.SenderName) || contains(message.SenderAddress)
	case "to":
		return contains(message.Recipients) || slices.ContainsFunc(message.Addresses[1:], contains)
	case "is":
		return value == "unread" && message.IsUnread || value == "read" && !message.IsUnread
	case "has":
		return len(message.AttachmentNames) > 0
	case "on", "after", "before":
		date, ok := ReadFilterDate(tag.Value, now)
		if !ok {
			return true
		}
		day := dateOf(localTime(message.ReceivedAt, now)).String()
		switch tag.Key {
		case "on":
			return day >= date.First.String() && day < date.AfterLast.String()
		case "after":
			return day >= date.First.String()
		}
		return day < date.AfterLast.String()
	}
	return true
}

type ShownMessage struct {
	MessageID     string `json:"messageId"`
	SenderName    string `json:"senderName"`
	SenderAddress string `json:"senderAddress"`
	Recipients    string `json:"recipients"`
	DateLabel     string `json:"dateLabel"`
	// BodyHTML is safe to show. Images from other websites are left out until loaded.
	BodyHTML                   string   `json:"bodyHtml"`
	AttachmentNames            []string `json:"attachmentNames"`
	HasRemoteImages            bool     `json:"hasRemoteImages"`
	AlwaysLoadImagesFromSender bool     `json:"alwaysLoadImagesFromSender"`
	// PhishingHints are signs that the email pretends to come from someone else.
	PhishingHints []string `json:"phishingHints"`
	// SenderIsVerified: the sender's domain vouched for the email (DMARC passed).
	SenderIsVerified bool `json:"senderIsVerified"`
	// BrandLogo is the logo the sender's domain publishes, as a data address.
	BrandLogo *string `json:"brandLogo"`
	// Bundle is "newsletters" or "notifications" when the sender's mail is bundled.
	Bundle *string `json:"bundle"`
	// CanUnsubscribe: the email says how to leave its list, and the person hasn't yet.
	CanUnsubscribe bool `json:"canUnsubscribe"`
	IsUnsubscribed bool `json:"isUnsubscribed"`
	// AddressLines are From, Reply-To, To, Cc and Bcc with everyone's name and address, for
	// when the person wants to see who exactly it was between.
	AddressLines []AddressLine `json:"addressLines"`
	// Meeting is a meeting the email invites to, shown as a small card inside it.
	Meeting *MeetingInEmail `json:"meeting"`
	// LinkedPassages stay marked in the email.
	LinkedPassages []LinkedPassage `json:"linkedPassages"`
}

type MeetingInEmail struct {
	InvitationID string `json:"invitationId"`
	Title        string `json:"title"`
	// WhenLabel is "Sat 5 Dec · 08:30–13:00".
	WhenLabel    string `json:"whenLabel"`
	Location     string `json:"location"`
	IsInCalendar bool   `json:"isInCalendar"`
	// CanAnswer: the person is among the attendees, so the card offers Accept, Maybe and Decline.
	CanAnswer bool `json:"canAnswer"`
	// Answer is "accepted", "tentative", "declined", or "" before the person answers.
	Answer string `json:"answer"`
	// IsCancelled: the email cancels the meeting.
	IsCancelled bool `json:"isCancelled"`
	// EventID and CalendarName are the event once it's in a calendar.
	EventID      string `json:"eventId"`
	CalendarName string `json:"calendarName"`
}

type AddressLine struct {
	// Label is "From", "Reply to", "To", "Cc" or "Bcc".
	Label string `json:"label"`
	// People are "Anna Ferri <anna@example.com>", one for each person.
	People []string `json:"people"`
}

type storedMessage struct {
	messageID          string
	senderName         string
	senderAddress      string
	recipients         string
	subject            string
	recipientAddresses string
	preview            string
	receivedAt         int64
	isUnread           bool
	mailbox            string
	hasAttachments     bool
	hasRemoteImages    bool
	rawMessageFile     string
}

const selectStoredMessages = `SELECT messages.id, sender_name, sender_address, recipients, subject, preview, received_at, is_read,
            mailbox, has_remote_images, raw_message_file, accounts.email_address, recipient_addresses,
            has_attachments
     FROM messages JOIN accounts ON accounts.id = messages.account_id`

type rowScanner interface {
	Scan(targets ...any) error
}

func scanStoredMessage(row rowScanner) (storedMessage, error) {
	var message storedMessage
	var isRead bool
	var userAddress string
	err := row.Scan(&message.messageID, &message.senderName, &message.senderAddress, &message.recipients, &message.subject,
		&message.preview, &message.receivedAt, &isRead, &message.mailbox, &message.hasRemoteImages, &message.rawMessageFile,
		&userAddress, &message.recipientAddresses, &message.hasAttachments)
	if message.senderAddress == userAddress {
		message.senderName = "Me"
	}
	message.subject = shownSubject(message.subject)
	message.isUnread = !isRead
	return message, err
}

// readConversationScreen shows shownMessageID, or the newest message when it's not given.
// Trashed messages are left out, unless the whole conversation is in the trash.
func readConversationScreen(runner sqlRunner, savedMessages *savedMessageFiles, conversationID string, shownMessageID *string, now time.Time) (*ConversationScreen, error) {
	storedMessages, err := queryAll(runner, func(rows *sql.Rows) (storedMessage, error) { return scanStoredMessage(rows) },
		selectStoredMessages+" WHERE conversation_id = ?1 ORDER BY received_at", conversationID)
	if err != nil {
		return nil, err
	}
	notTrashed := keepRows(storedMessages, func(message storedMessage) bool { return message.mailbox != "trash" })
	if len(notTrashed) > 0 {
		storedMessages = notTrashed
	}
	if len(storedMessages) == 0 {
		return nil, nil
	}
	first, newest := storedMessages[0], storedMessages[len(storedMessages)-1]

	screen := ConversationScreen{ConversationID: conversationID, Subject: first.subject}
	err = runner.QueryRow(`SELECT accounts.id, display_name, color FROM accounts JOIN messages ON messages.account_id = accounts.id
         WHERE messages.id = ?1`, first.messageID).Scan(&screen.AccountID, &screen.AccountName, &screen.AccountColor)
	if err != nil {
		return nil, err
	}
	shown := newest
	if shownMessageID != nil {
		for _, message := range storedMessages {
			if message.messageID == *shownMessageID {
				shown = message
			}
		}
	}

	for _, message := range storedMessages {
		attachmentNames := []string{}
		if message.hasAttachments {
			attachmentNames = attachmentNamesOf(savedMessages, message.rawMessageFile)
		}
		screen.Messages = append(screen.Messages, ConversationMessage{
			MessageID:       message.messageID,
			SenderName:      message.senderName,
			SenderAddress:   message.senderAddress,
			Recipients:      message.recipients,
			Addresses:       append([]string{strings.ToLower(message.senderAddress)}, strings.Fields(message.recipientAddresses)...),
			Preview:         message.preview,
			TimeLabel:       shortTimeLabel(message.receivedAt, now),
			DateLabel:       fullTimeLabel(message.receivedAt, now),
			IsUnread:        message.isUnread,
			IsShown:         message.messageID == shown.messageID,
			AttachmentNames: attachmentNames,
			ReceivedAt:      message.receivedAt,
		})
		screen.IsUnread = screen.IsUnread || message.isUnread
		screen.IsInInbox = screen.IsInInbox || message.mailbox == "inbox"
	}
	if screen.ShownMessage, err = readShownMessage(runner, savedMessages, shown, now); err != nil {
		return nil, err
	}
	if screen.Linked, err = readLinkedToConversation(runner, conversationID, now); err != nil {
		return nil, err
	}
	if screen.IssuesToLink, err = readIssuesToLink(runner, conversationID); err != nil {
		return nil, err
	}
	if screen.SuggestedReply, err = readSuggestedReply(runner, conversationID); err != nil {
		return nil, err
	}
	if screen.Outgoing, err = readOutgoingReplies(runner, conversationID, now); err != nil {
		return nil, err
	}
	return &screen, nil
}

func readSuggestedReply(runner sqlRunner, conversationID string) (*SuggestedReply, error) {
	var reply SuggestedReply
	found, err := queryOptional(runner, `SELECT id, suggested_text, suggested_by FROM drafts
             WHERE suggested_by != '' AND send_at IS NULL
               AND replying_to_message_id IN (SELECT id FROM messages WHERE conversation_id = ?1)
             ORDER BY updated_at DESC LIMIT 1`, []any{conversationID}, &reply.DraftID, &reply.Text, &reply.SuggestedBy)
	if err != nil || !found {
		return nil, err
	}
	return &reply, nil
}

func readOutgoingReplies(runner sqlRunner, conversationID string, now time.Time) ([]OutgoingReply, error) {
	return queryAll(runner, func(rows *sql.Rows) (OutgoingReply, error) {
		var reply OutgoingReply
		var body, below string
		var updatedAt int64
		if err := rows.Scan(&reply.DraftID, &reply.Recipients, &body, &below, &updatedAt, &reply.Problem); err != nil {
			return reply, err
		}
		written := strings.TrimSuffix(body, below)
		preview := []rune(strings.Join(strings.Fields(written), " "))
		reply.Preview = string(preview[:min(len(preview), 160)])
		reply.TimeLabel = shortTimeLabel(updatedAt, now)
		return reply, nil
	}, `SELECT id, to_addresses, body, below, updated_at, send_problem FROM drafts
         WHERE (send_at IS NOT NULL OR send_problem != '')
           AND replying_to_message_id IN (SELECT id FROM messages WHERE conversation_id = ?1)
         ORDER BY updated_at`, conversationID)
}

// attachmentNamesOf are the names of the files attached to a saved message (not the images shown in it).
func attachmentNamesOf(savedMessages *savedMessageFiles, rawMessageFile string) []string {
	contents, err := savedMessages.read(rawMessageFile)
	if err != nil {
		return []string{}
	}
	return contents.attachmentNames
}

// filedAttachments are the attachments not shown as pictures in the body. Many mail apps give
// every attachment a Content-ID, so only one the HTML body points at (cid:) is a picture.
func filedAttachments(parsed *mailmessage.Message) []*mailmessage.Part {
	var bodyHTML strings.Builder
	for _, part := range parsed.HTMLBodyParts() {
		if part.ContentType.Is("text", "html") {
			bodyHTML.WriteString(part.Text())
		}
	}
	return keepRows(parsed.Attachments(), func(part *mailmessage.Part) bool {
		return part.ContentID == "" || !strings.Contains(bodyHTML.String(), "cid:"+part.ContentID)
	})
}

func attachmentNameOrDefault(part *mailmessage.Part) string {
	if name, hasName := part.AttachmentName(); hasName {
		return name
	}
	return "attachment"
}

func attachmentNames(parsed *mailmessage.Message) []string {
	names := []string{}
	for _, part := range filedAttachments(parsed) {
		names = append(names, attachmentNameOrDefault(part))
	}
	return names
}

func parseSavedMessage(runner sqlRunner, vaultFolder string, messageID string) (*mailmessage.Message, error) {
	rawMessage, err := readRawMessage(runner, vaultFolder, messageID)
	if err != nil {
		return nil, err
	}
	parsed, isParsed := mailmessage.Parse(rawMessage)
	if !isParsed {
		return nil, errors.New("the saved message could not be parsed")
	}
	return parsed, nil
}

// saveAttachment saves the message's indexth attachment (as attachmentNames lists them)
// in folder, under a name no other file there has, and returns its path.
func saveAttachment(runner sqlRunner, vaultFolder string, messageID string, index int, folder string) (string, error) {
	parsed, err := parseSavedMessage(runner, vaultFolder, messageID)
	if err != nil {
		return "", err
	}
	attachments := filedAttachments(parsed)
	if index < 0 || index >= len(attachments) {
		return "", errors.New("This email has no such attachment.")
	}
	attachment := attachments[index]
	name := safeFileName(attachmentNameOrDefault(attachment))
	// Saved before and still there: that copy is used, not a new one.
	if saved, found := sameFileIn(folder, name, attachment.Contents); found {
		return saved, nil
	}
	path := freePath(folder, name)
	if err := os.WriteFile(path, attachment.Contents, 0o644); err != nil {
		return "", fmt.Errorf("saving %s: %w", path, err)
	}
	return path, nil
}

// sameFileIn is folder/name, or a numbered copy of it, holding exactly contents.
func sameFileIn(folder string, name string, contents []byte) (string, bool) {
	for number := 1; number <= 50; number++ {
		path := numberedPath(folder, name, number)
		information, err := os.Stat(path)
		if err != nil {
			return "", false
		}
		if information.Size() == int64(len(contents)) {
			if saved, err := os.ReadFile(path); err == nil && bytes.Equal(saved, contents) {
				return path, true
			}
		}
	}
	return "", false
}

// saveAttachmentsAsZip saves every attachment of the message in one zip file in folder, named
// after the email's subject, and returns its path.
func saveAttachmentsAsZip(runner sqlRunner, vaultFolder string, messageID string, folder string) (string, error) {
	parsed, err := parseSavedMessage(runner, vaultFolder, messageID)
	if err != nil {
		return "", err
	}
	attachments := filedAttachments(parsed)
	if len(attachments) == 0 {
		return "", errors.New("This email has no attachments.")
	}
	subject, hasSubject := parsed.Subject()
	if !hasSubject {
		subject = "Attachments"
	}
	path := freePath(folder, safeFileName(baseSubject(subject))+".zip")
	file, err := os.Create(path)
	if err != nil {
		return "", fmt.Errorf("saving %s: %w", path, err)
	}
	defer file.Close()
	archive := zip.NewWriter(file)
	var namesUsed []string
	for _, attachment := range attachments {
		name := safeFileName(attachmentNameOrDefault(attachment))
		original := name
		for number := 2; slices.Contains(namesUsed, name); number++ {
			name = numberedName(original, number)
		}
		writer, err := archive.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate, Modified: time.Now()})
		if err != nil {
			return "", err
		}
		if _, err := writer.Write(attachment.Contents); err != nil {
			return "", err
		}
		namesUsed = append(namesUsed, name)
	}
	if err := archive.Close(); err != nil {
		return "", err
	}
	return path, file.Close()
}

// safeFileName is the name without folders or characters file systems refuse.
func safeFileName(name string) string {
	cleaned := strings.Map(func(character rune) rune {
		switch {
		case character == '/' || character == '\\' || character == ':':
			return '-'
		case unicode.IsControl(character):
			return ' '
		}
		return character
	}, name)
	cleaned = strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(cleaned), "."))
	if cleaned == "" {
		return "attachment"
	}
	return cleaned
}

// numberedName is "name (2).ext" for number 2; the name itself for 1.
func numberedName(name string, number int) string {
	if number == 1 {
		return name
	}
	if dot := strings.LastIndex(name, "."); dot > 0 {
		return fmt.Sprintf("%s (%d)%s", name[:dot], number, name[dot:])
	}
	return fmt.Sprintf("%s (%d)", name, number)
}

func numberedPath(folder string, name string, number int) string {
	return filepath.Join(folder, numberedName(name, number))
}

// freePath is folder/name, or folder/name (2).ext and so on when that is taken.
func freePath(folder string, name string) string {
	for number := 1; ; number++ {
		path := numberedPath(folder, name, number)
		if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
			return path
		}
	}
}

// readMessage is one message of a conversation as it shows open, whichever it is.
func readMessage(runner sqlRunner, savedMessages *savedMessageFiles, messageID string, now time.Time) (*ShownMessage, error) {
	stored, err := scanStoredMessage(runner.QueryRow(selectStoredMessages+" WHERE messages.id = ?1", messageID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	shown, err := readShownMessage(runner, savedMessages, stored, now)
	return &shown, err
}

func readShownMessage(runner sqlRunner, savedMessages *savedMessageFiles, shown storedMessage, now time.Time) (ShownMessage, error) {
	message := ShownMessage{
		MessageID:       shown.messageID,
		SenderName:      shown.senderName,
		SenderAddress:   shown.senderAddress,
		Recipients:      shown.recipients,
		DateLabel:       fullTimeLabel(shown.receivedAt, now),
		HasRemoteImages: shown.hasRemoteImages,
	}
	contents, err := savedMessages.read(shown.rawMessageFile)
	if err != nil {
		return message, err
	}
	err = runner.QueryRow("SELECT count(*) > 0 FROM senders_with_images_allowed WHERE sender_address = ?1", shown.senderAddress).
		Scan(&message.AlwaysLoadImagesFromSender)
	if err != nil {
		return message, err
	}
	var senderIsKnown bool
	err = runner.QueryRow(`SELECT EXISTS (SELECT 1 FROM people_i_wrote_to WHERE email_address = ?1)
             OR EXISTS (SELECT 1 FROM sender_decisions WHERE sender_or_domain = ?1 AND decision = 'allowed')`,
		shown.senderAddress).Scan(&senderIsKnown)
	if err != nil {
		return message, err
	}
	message.SenderIsVerified = contents.senderPassedDMARC
	logo, _, err := readBrandLogo(runner, senderDomain(shown.senderAddress))
	if err != nil {
		return message, err
	}
	if logo.Valid && message.SenderIsVerified {
		message.BrandLogo = &logo.String
	}
	// A sender whose domain vouched for the email shows its pictures without asking.
	if message.SenderIsVerified {
		message.AlwaysLoadImagesFromSender = true
	}
	err = runner.QueryRow("SELECT bundle FROM message_sorting WHERE message_id = ?1", shown.messageID).Scan(&message.Bundle)
	if err != nil {
		return message, err
	}
	err = runner.QueryRow("SELECT EXISTS (SELECT 1 FROM unsubscribed_senders WHERE sender_address = ?1)",
		strings.ToLower(shown.senderAddress)).Scan(&message.IsUnsubscribed)
	if err != nil {
		return message, err
	}
	message.PhishingHints = phishingHints(senderToCheck{
		displayName:           contents.senderDisplayName,
		address:               shown.senderAddress,
		replyToAddress:        contents.replyToAddress,
		authenticationResults: contents.authenticationResults,
		isKnown:               senderIsKnown,
	})
	message.BodyHTML = contents.safeBodyHTML
	message.AttachmentNames = contents.attachmentNames
	message.CanUnsubscribe = !message.IsUnsubscribed && contents.canBeUnsubscribedFrom
	message.AddressLines = contents.addressLines
	message.Meeting, err = readMeetingInEmail(runner, shown.messageID, now)
	if err != nil {
		return message, err
	}
	message.LinkedPassages, err = readLinkedPassages(runner, shown.messageID)
	return message, err
}

func readMeetingInEmail(runner sqlRunner, messageID string, now time.Time) (*MeetingInEmail, error) {
	findsMeetings, err := isSettingOn(runner, "find_meetings_in_mail")
	if err != nil || !findsMeetings {
		return nil, err
	}
	var meeting MeetingInEmail
	var startsAt, endsAt int64
	var isAllDay bool
	found, err := queryOptional(runner, fmt.Sprintf(`SELECT id, title, starts_at, ends_at, is_all_day, location, NOT (%s),
                    my_address != '' AND organizer_address != '' AND lower(organizer_address) != lower(my_address),
                    coalesce(answer, ''), method = 'CANCEL'
                 FROM invitations WHERE message_id = ?1 ORDER BY starts_at LIMIT 1`, notInACalendarYet), []any{messageID},
		&meeting.InvitationID, &meeting.Title, &startsAt, &endsAt, &isAllDay, &meeting.Location, &meeting.IsInCalendar,
		&meeting.CanAnswer, &meeting.Answer, &meeting.IsCancelled)
	if err != nil || !found {
		return nil, err
	}
	if meeting.IsInCalendar {
		_, err = queryOptional(runner, `SELECT events.id, calendars.name FROM events JOIN calendars ON calendars.id = events.calendar_id
                 WHERE (events.uid = (SELECT uid FROM invitations WHERE id = ?1)
                        OR events.from_message_id = (SELECT message_id FROM invitations WHERE id = ?1))
                   AND events.deleted_at IS NULL LIMIT 1`,
			[]any{meeting.InvitationID}, &meeting.EventID, &meeting.CalendarName)
		if err != nil {
			return nil, err
		}
	}
	starts := localTime(startsAt, now)
	if isAllDay {
		meeting.WhenLabel = starts.Format("Mon 2 Jan · all day")
	} else {
		meeting.WhenLabel = starts.Format("Mon 2 Jan · 15:04") + "–" + localTime(endsAt, now).Format("15:04")
	}
	return &meeting, nil
}

func addressLines(parsed *mailmessage.Message) []AddressLine {
	from := parsed.From()
	replyTo := parsed.ReplyTo()
	if slices.Equal(replyTo, from) {
		replyTo = nil
	}
	lines := []AddressLine{}
	for _, list := range []struct {
		label     string
		addresses []mailmessage.Address
	}{{"From", from}, {"Reply to", replyTo}, {"To", parsed.To()}, {"Cc", parsed.Cc()}, {"Bcc", parsed.Bcc()}} {
		var people []string
		for _, person := range list.addresses {
			if person.Address == "" {
				continue
			}
			if name := strings.TrimSpace(person.Name); name != "" {
				people = append(people, name+" <"+person.Address+">")
			} else {
				people = append(people, person.Address)
			}
		}
		if len(people) > 0 {
			lines = append(lines, AddressLine{Label: list.label, People: people})
		}
	}
	return lines
}

func senderDomain(senderAddress string) string {
	return senderAddress[strings.LastIndex(senderAddress, "@")+1:]
}

// readSafeBodyHTML is the safe HTML of a saved message, for loading its remote images.
func readSafeBodyHTML(runner sqlRunner, savedMessages *savedMessageFiles, messageID string) (string, error) {
	var rawMessageFile string
	if err := runner.QueryRow("SELECT raw_message_file FROM messages WHERE id = ?1", messageID).Scan(&rawMessageFile); err != nil {
		return "", err
	}
	contents, err := savedMessages.read(rawMessageFile)
	if err != nil {
		return "", err
	}
	return contents.safeBodyHTML, nil
}

// readRawMessage is the message exactly as it came from the server.
func readRawMessage(runner sqlRunner, vaultFolder string, messageID string) ([]byte, error) {
	var rawMessageFile string
	if err := runner.QueryRow("SELECT raw_message_file FROM messages WHERE id = ?1", messageID).Scan(&rawMessageFile); err != nil {
		return nil, err
	}
	return readSavedMessage(vaultFolder, rawMessageFile)
}

func readSavedMessage(vaultFolder string, rawMessageFile string) ([]byte, error) {
	contents, err := os.ReadFile(filepath.Join(vaultFolder, rawMessageFile))
	if err != nil {
		return nil, fmt.Errorf("reading the saved copy of %s: %w", rawMessageFile, err)
	}
	return contents, nil
}

// safeBodyHTML: images sent inside the email (cid: addresses) are shown in place.
func safeBodyHTML(parsed *mailmessage.Message) string {
	hasHTMLBody := false
	for _, part := range parsed.HTMLBodyParts() {
		hasHTMLBody = hasHTMLBody || part.ContentType.Is("text", "html")
	}
	if !hasHTMLBody {
		text, _ := parsed.BodyText(0)
		return plainTextAsHTML(text)
	}
	body, _ := parsed.BodyHTML(0)
	safe := makeHTMLSafeToShow(body)
	for _, part := range parsed.Parts {
		if part.ContentID == "" || part.ContentType.Type == "" {
			continue
		}
		image := fmt.Sprintf("data:%s/%s;base64,%s", part.ContentType.Type, part.ContentType.Subtype,
			base64.StdEncoding.EncodeToString(part.Contents))
		safe = strings.ReplaceAll(safe, `"cid:`+part.ContentID+`"`, `"`+image+`"`)
	}
	return safe
}
