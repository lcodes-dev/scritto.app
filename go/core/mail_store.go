package core

import (
	"database/sql"
	"errors"
	"html"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"

	"scritto/mailmessage"
)

type newMessage struct {
	accountID    string
	mailbox      string
	serverFolder *string
	serverUID    *uint32
	rawMessage   []byte
	isRead       bool
}

// saveNewMessage keeps the raw message as a file in the vault (so it survives
// the server deleting it), then indexes it for lists, conversations and search.
func saveNewMessage(runner sqlRunner, vaultFolder string, message newMessage) (string, error) {
	parsed, found := mailmessage.Parse(message.rawMessage)
	if !found {
		return "", errors.New("the message could not be parsed")
	}
	messageID := newUlid()
	rawMessageFile := message.accountID + "/" + messageID + ".eml"
	rawMessagePath := filepath.Join(vaultFolder, rawMessageFile)
	if err := os.MkdirAll(filepath.Dir(rawMessagePath), 0o755); err != nil {
		return "", err
	}
	if err := os.WriteFile(rawMessagePath, message.rawMessage, 0o644); err != nil {
		return "", err
	}

	messageIDHeader := parsed.MessageID()
	repliedTo := repliedToMessageIDs(parsed)
	conversationID, err := joinConversation(runner, message.accountID, messageIDHeader, repliedTo)
	if err != nil {
		return "", err
	}
	senderName, senderAddress := firstNameAndAddress(parsed.From())
	subject, hasSubject := parsed.Subject()
	subject = strings.TrimSpace(subject)
	if !hasSubject {
		subject = "(no subject)"
	}
	bodyText, _ := parsed.BodyText(0)
	bodyHTML, _ := parsed.BodyHTML(0)
	recipientAddresses := allAddresses(parsed.To(), parsed.Cc(), parsed.Bcc())
	if message.mailbox == "inbox" {
		// New mail in a conversation put off until later brings it back now.
		if _, err := runner.Exec("UPDATE messages SET later_until = NULL WHERE conversation_id = ?1 AND later_until IS NOT NULL",
			conversationID); err != nil {
			return "", err
		}
	}
	if message.mailbox == "sent" {
		for _, address := range strings.Fields(recipientAddresses) {
			added, err := runner.Exec("INSERT OR IGNORE INTO people_i_wrote_to (email_address) VALUES (?1)", address)
			if err != nil {
				return "", err
			}
			// Mail from someone the person now wrote to leaves its bundle.
			if isNew, _ := added.RowsAffected(); isNew > 0 {
				if err := sortConversationsFrom(runner, address); err != nil {
					return "", err
				}
			}
		}
	}
	var receivedAt int64
	if date, found := parsed.Date(); found {
		receivedAt = date.Unix()
	}
	var bundleGuess any
	if guess := guessBundle(parsed, senderAddress); guess != "" {
		bundleGuess = guess
	}
	if _, err := runner.Exec(`INSERT INTO messages (id, account_id, conversation_id, mailbox, server_folder, server_uid, message_id_header,
                               replied_to_message_ids, sender_name, sender_address, recipients, recipient_addresses,
                               subject, preview, received_at, is_read, has_attachments, has_remote_images,
                               raw_message_file, bundle_guess, sender_is_verified, sender_was_checked)
         VALUES (?1, ?2, ?3, ?4, ?5, ?6, ?7, ?8, ?9, ?10, ?11, ?12, ?13, ?14, ?15, ?16, ?17, ?18, ?19, ?20, ?21, 1)`,
		messageID, message.accountID, conversationID, message.mailbox, message.serverFolder, message.serverUID, messageIDHeader,
		strings.Join(repliedTo, " "), senderName, senderAddress, allNames(parsed.To()), recipientAddresses,
		subject, previewOf(bodyText), receivedAt, message.isRead, parsed.HasAttachments(), hasRemoteImages(bodyHTML),
		rawMessageFile, bundleGuess, senderPassedDMARC(parsed)); err != nil {
		return "", err
	}
	if message.mailbox == "inbox" {
		isTrusted, err := isTrustedSender(runner, senderAddress)
		if err != nil {
			return "", err
		}
		if !isTrusted && looksLikeSpam(parsed) {
			if err := changeByRule(runner, messageID, MoveToMailbox, "spam"); err != nil {
				return "", err
			}
		}
		if err := saveInvitations(runner, messageID, parsed); err != nil {
			return "", err
		}
		if err := runRulesOnNewMessage(runner, messageID); err != nil {
			return "", err
		}
	}
	_, err = runner.Exec("INSERT INTO message_search (message_id, sender, subject, body_text) VALUES (?1, ?2, ?3, ?4)",
		messageID, senderName+" "+senderAddress, subject, bodyText)
	return messageID, err
}

// findSavedMessage is the saved message with this Message-ID header, or "".
func findSavedMessage(runner sqlRunner, accountID string, messageIDHeader string) (string, error) {
	if messageIDHeader == "" {
		return "", nil
	}
	var messageID string
	_, err := queryOptional(runner, "SELECT id FROM messages WHERE account_id = ?1 AND message_id_header = ?2",
		[]any{accountID, messageIDHeader}, &messageID)
	return messageID, err
}

func repliedToMessageIDs(parsed *mailmessage.Message) []string {
	var ids []string
	for _, list := range [][]string{parsed.References(), parsed.InReplyTo()} {
		for _, id := range list {
			if !containsString(ids, id) {
				ids = append(ids, id)
			}
		}
	}
	return ids
}

// joinConversation: a message belongs to the conversation of any message it
// replies to, any message that replied to it, and any message replying to
// the same one, in whatever order they arrive.
func joinConversation(runner sqlRunner, accountID string, messageIDHeader string, repliedTo []string) (string, error) {
	var relatedIDs []string
	for _, id := range append([]string{messageIDHeader}, repliedTo...) {
		if id != "" {
			relatedIDs = append(relatedIDs, id)
		}
	}
	// A reply can name messages that so far sat in different conversations
	// (they arrived before the mail linking them): they all become one.
	var found []string
	for _, id := range relatedIDs {
		var conversationID string
		exists, err := queryOptional(runner,
			"SELECT conversation_id FROM conversation_message_ids WHERE account_id = ?1 AND message_id_header = ?2",
			[]any{accountID, id}, &conversationID)
		if err != nil {
			return "", err
		}
		if exists && !containsString(found, conversationID) {
			found = append(found, conversationID)
		}
	}
	conversationID := newUlid()
	if len(found) > 0 {
		conversationID = found[0]
		for _, other := range found[1:] {
			if err := mergeConversation(runner, other, conversationID); err != nil {
				return "", err
			}
		}
	}
	for _, id := range relatedIDs {
		if _, err := runner.Exec(`INSERT OR IGNORE INTO conversation_message_ids (account_id, message_id_header, conversation_id)
             VALUES (?1, ?2, ?3)`, accountID, id, conversationID); err != nil {
			return "", err
		}
	}
	return conversationID, nil
}

// mergeConversation moves everything of conversation from into into.
func mergeConversation(runner sqlRunner, from string, into string) error {
	for _, statement := range []string{
		"UPDATE conversation_message_ids SET conversation_id = ?2 WHERE conversation_id = ?1",
		"UPDATE messages SET conversation_id = ?2 WHERE conversation_id = ?1",
		"UPDATE ai_activity SET conversation_id = ?2 WHERE conversation_id = ?1",
	} {
		if _, err := runner.Exec(statement, from, into); err != nil {
			return err
		}
	}
	return nil
}

// joinSplitConversations joins conversations saved apart that belong
// together, for mail saved before conversations could merge.
func joinSplitConversations(runner sqlRunner) error {
	rows, err := runner.Query("SELECT account_id, message_id_header, replied_to_message_ids FROM messages ORDER BY received_at")
	if err != nil {
		return err
	}
	type savedMessage struct{ accountID, messageIDHeader, repliedTo string }
	var messages []savedMessage
	for rows.Next() {
		var message savedMessage
		if err := rows.Scan(&message.accountID, &message.messageIDHeader, &message.repliedTo); err != nil {
			rows.Close()
			return err
		}
		messages = append(messages, message)
	}
	rows.Close()
	for _, message := range messages {
		if _, err := joinConversation(runner, message.accountID, message.messageIDHeader, strings.Fields(message.repliedTo)); err != nil {
			return err
		}
	}
	return nil
}

func firstNameAndAddress(addresses []mailmessage.Address) (string, string) {
	if len(addresses) == 0 {
		return "Unknown sender", ""
	}
	emailAddress := strings.ToLower(addresses[0].Address)
	name := strings.TrimSpace(addresses[0].Name)
	if name == "" {
		name = strings.SplitN(emailAddress, "@", 2)[0]
	}
	return name, emailAddress
}

func allNames(addresses []mailmessage.Address) string {
	var names []string
	for _, person := range addresses {
		if person.Name != "" {
			names = append(names, person.Name)
		} else {
			names = append(names, person.Address)
		}
	}
	return strings.Join(names, ", ")
}

// allAddresses is " anna@example.com marco@example.com ", so one address can
// be found with a simple text search for " address ".
func allAddresses(addressLists ...[]mailmessage.Address) string {
	var addresses []string
	for _, list := range addressLists {
		for _, person := range list {
			if person.Address != "" {
				addresses = append(addresses, strings.ToLower(person.Address))
			}
		}
	}
	return " " + strings.Join(addresses, " ") + " "
}

func previewOf(bodyText string) string {
	var words []string
	for _, line := range textLines(bodyText) {
		if strings.HasPrefix(strings.TrimLeftFunc(line, unicode.IsSpace), ">") {
			continue
		}
		words = append(words, strings.Fields(withoutInvisibleCharacters(html.UnescapeString(line)))...)
	}
	collapsed := []rune(withoutQuotedMail(strings.Join(words, " ")))
	if len(collapsed) > 200 {
		collapsed = collapsed[:200]
	}
	return string(collapsed)
}

// withoutInvisibleCharacters drops the characters newsletters pad their preview text with, such as
// zero-width joiners and marks on nothing, and makes the wide blank ones plain spaces.
func withoutInvisibleCharacters(text string) string {
	var kept []rune
	for _, character := range text {
		isAlone := len(kept) == 0 || kept[len(kept)-1] == ' '
		switch {
		case character == '\u00ad' || character == '\u034f' || character == '\ufeff' ||
			(character >= '\u200b' && character <= '\u200f') || (character >= '\u2060' && character <= '\u2064'):
		case unicode.Is(unicode.Mn, character) && isAlone:
		case unicode.IsSpace(character) || character == '\u2007':
			kept = append(kept, ' ')
		default:
			kept = append(kept, character)
		}
	}
	return string(kept)
}

// quotedMailStart is where a reply's quote of earlier mail starts: "On … wrote:" in the usual
// languages, or an "Original Message" line.
var quotedMailStart = regexp.MustCompile(`(?i)(\b(On|Il|Le|Am|El|Op|Em|Den)\s.{4,250}?\s(wrote|ha scritto|a écrit|schrieb|escribió|schreef|escreveu|skrev)\s?:|-{2,}\s*(Original Message|Messaggio originale|Message d'origine|Ursprüngliche Nachricht|Mensaje original)).*$`)

// withoutQuotedMail is the text before the quote of earlier mail.
func withoutQuotedMail(text string) string {
	return strings.TrimSpace(quotedMailStart.ReplaceAllString(text, ""))
}

// BeforeQuotedMail is the text of a reply before the earlier mail it quotes, from its "On … wrote:" line
// or the first line starting with ">".
func BeforeQuotedMail(text string) string {
	return beforeQuotedMail(text)
}

func beforeQuotedMail(text string) string {
	if place := quotedMailStart.FindStringIndex(text); place != nil {
		text = text[:place[0]]
	}
	if place := quotedLine.FindStringIndex(text); place != nil {
		text = text[:place[0]]
	}
	return text
}

var quotedLine = regexp.MustCompile(`(?m)^[ \t]*>`)

// cutOffHTMLCode is an HTML code that an older preview cut in half at its end.
var cutOffHTMLCode = regexp.MustCompile(`&#?[a-zA-Z0-9]{0,8}$`)

// cleanSavedPreviews writes previews saved with HTML codes or invisible characters in them again.
func cleanSavedPreviews(runner sqlRunner) error {
	type savedPreview struct{ messageID, preview string }
	previews, err := queryAll(runner, func(rows *sql.Rows) (savedPreview, error) {
		var saved savedPreview
		return saved, rows.Scan(&saved.messageID, &saved.preview)
	}, "SELECT id, preview FROM messages WHERE preview LIKE '%&%' OR preview LIKE '%:%' OR preview LIKE '%---%' OR preview GLOB '*[\u00ad\u0300-\u036f\u034f\u200b-\u200f\u2007\u2060-\u2064\ufeff]*'")
	if err != nil {
		return err
	}
	for _, saved := range previews {
		cleaned := strings.Join(strings.Fields(withoutInvisibleCharacters(html.UnescapeString(cutOffHTMLCode.ReplaceAllString(saved.preview, "")))), " ")
		if cleaned = withoutQuotedMail(cleaned); cleaned != saved.preview {
			if _, err := runner.Exec("UPDATE messages SET preview = ?2 WHERE id = ?1", saved.messageID, cleaned); err != nil {
				return err
			}
		}
	}
	return nil
}

// looksLikeSpam: the receiving server's spam filter said so (SpamAssassin, Rspamd and most hosts
// write X-Spam-Flag or X-Spam-Status), or the sender's domain asks that mail failing DMARC is kept
// out of the inbox and this mail failed it.
func looksLikeSpam(parsed *mailmessage.Message) bool {
	if flag, found := parsed.Headers.GetRaw("X-Spam-Flag"); found && strings.EqualFold(strings.TrimSpace(flag), "yes") {
		return true
	}
	if status, found := parsed.Headers.GetRaw("X-Spam-Status"); found && strings.HasPrefix(strings.ToLower(strings.TrimSpace(status)), "yes") {
		return true
	}
	results, found := parsed.Headers.GetRaw("Authentication-Results")
	results = strings.ToLower(results)
	return found && strings.Contains(results, "dmarc=fail") &&
		(strings.Contains(results, "p=reject") || strings.Contains(results, "p=quarantine"))
}

// isTrustedSender: the person wrote to them, or let them in, so their mail is never moved to spam.
func isTrustedSender(runner sqlRunner, senderAddress string) (bool, error) {
	var isTrusted bool
	err := runner.QueryRow(`SELECT EXISTS (SELECT 1 FROM people_i_wrote_to WHERE email_address = ?1)
             OR EXISTS (SELECT 1 FROM sender_decisions WHERE sender_or_domain = ?1 AND decision = 'allowed')`,
		strings.ToLower(senderAddress)).Scan(&isTrusted)
	return isTrusted, err
}
