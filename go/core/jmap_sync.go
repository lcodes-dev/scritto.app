package core

// Keeps a Fastmail account in step with its JMAP server.
//
// A pass sends the changes made in Scritto, then asks what changed since the
// email state saved last time. The first pass, or one where the server can no
// longer tell, looks at every email in the mailboxes Scritto shows. A message
// moved elsewhere is an update on the same email, so it is found by its id.

import (
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"

	"scritto/mailmessage"
)

const (
	emailsPerQuery = 500
	emailsPerGet   = 50
)

var (
	jmapEmailProperties = []string{"id", "blobId", "mailboxIds", "keywords", "messageId"}
	jmapMailboxOrder    = []string{"inbox", "sent", "trash", "spam", "archive"}
)

// serverMailboxes are server mailbox ids by Scritto mailbox ("inbox", "archive", ...).
type serverMailboxes map[string]string

func syncJmapAccount(scritto *Scritto, accountID string, client *jmapClient) error {
	mailboxes, err := findJmapFolders(client)
	if err != nil {
		return err
	}
	if err := saveJmapFolders(scritto.changes, accountID, mailboxes); err != nil {
		return err
	}
	if err := sendJmapPendingChanges(scritto, accountID, client, mailboxes); err != nil {
		return err
	}
	var savedState string
	if err := scritto.changes.QueryRow("SELECT jmap_email_state FROM accounts WHERE id = ?1", accountID).Scan(&savedState); err != nil {
		return err
	}
	changedIDs, destroyedIDs, newState, canTell, err := changedEmailIDs(client, savedState)
	if err != nil {
		return err
	}
	if canTell {
		if err := noteJmapMessagesThatLeft(scritto.changes, accountID, destroyedIDs); err != nil {
			return err
		}
		if err := saveJmapNewMessagesAndReadStates(scritto, accountID, client, mailboxes, changedIDs); err != nil {
			return err
		}
	} else {
		before, err := client.call("Email/get", map[string]any{"ids": []string{}})
		if err != nil {
			return err
		}
		allIDs, err := everyEmailID(client, mailboxes)
		if err != nil {
			return err
		}
		if err := saveJmapNewMessagesAndReadStates(scritto, accountID, client, mailboxes, allIDs); err != nil {
			return err
		}
		newState = jsonString(jsonAt(before, "state"))
	}
	if _, err := scritto.changes.Exec("UPDATE accounts SET jmap_email_state = ?2 WHERE id = ?1", accountID, newState); err != nil {
		return err
	}
	scritto.announceChange()
	return nil
}

func findJmapFolders(client *jmapClient) (serverMailboxes, error) {
	answer, err := client.call("Mailbox/get", map[string]any{"ids": nil})
	if err != nil {
		return nil, err
	}
	mailboxes := serverMailboxes{}
	for _, serverMailbox := range jsonList(jsonAt(answer, "list")) {
		mailbox := jsonString(jsonAt(serverMailbox, "role"))
		if mailbox == "junk" {
			mailbox = "spam"
		} else if !slices.Contains(jmapMailboxOrder, mailbox) {
			continue
		}
		if _, known := mailboxes[mailbox]; !known {
			mailboxes[mailbox] = jsonString(jsonAt(serverMailbox, "id"))
		}
	}
	if _, found := mailboxes["archive"]; !found {
		created, err := client.call("Mailbox/set", map[string]any{
			"create": map[string]any{"archive": map[string]any{"name": "Archive", "role": "archive"}},
		})
		if err != nil {
			return nil, err
		}
		id := jsonString(jsonAt(created, "created", "archive", "id"))
		if id == "" {
			return nil, errors.New("Couldn't create the Archive mailbox.")
		}
		mailboxes["archive"] = id
	}
	return mailboxes, nil
}

// saveJmapFolders keeps them as server folders named by mailbox id, like an IMAP account's folders.
func saveJmapFolders(runner sqlRunner, accountID string, mailboxes serverMailboxes) error {
	if _, err := runner.Exec("DELETE FROM server_folders WHERE account_id = ?1", accountID); err != nil {
		return err
	}
	for mailbox, id := range mailboxes {
		if _, err := runner.Exec("INSERT INTO server_folders (account_id, name, mailbox) VALUES (?1, ?2, ?3)", accountID, id, mailbox); err != nil {
			return err
		}
	}
	return nil
}

type jmapPendingChange struct {
	id              string
	messageID       string
	kind            ChangeKind
	valueAfter      string
	serverEmailID   *string
	messageIDHeader string
	attempts        int
}

func sendJmapPendingChanges(scritto *Scritto, accountID string, client *jmapClient, mailboxes serverMailboxes) error {
	changes, err := queryAll(scritto.changes, func(rows *sql.Rows) (jmapPendingChange, error) {
		var change jmapPendingChange
		var serverEmailID sql.NullString
		err := rows.Scan(&change.id, &change.messageID, &change.kind, &change.valueAfter, &serverEmailID, &change.messageIDHeader, &change.attempts)
		if serverEmailID.Valid {
			change.serverEmailID = &serverEmailID.String
		}
		return change, err
	}, `SELECT pending_changes.id, target, change_kind, value_after, server_email_id, message_id_header, attempts
         FROM pending_changes JOIN messages ON messages.id = pending_changes.target
         WHERE state = 'waiting' AND messages.account_id = ?1
         ORDER BY pending_changes.id`, accountID)
	if err != nil {
		return err
	}
	for _, change := range changes {
		changeError := sendJmapChange(scritto, client, mailboxes, change)
		var changeRefused changeRefusedError
		if changeError != nil && !errors.As(changeError, &changeRefused) {
			return changeError
		}
		if err := recordChangeResult(scritto.changes, change.id, change.attempts, changeError); err != nil {
			return err
		}
	}
	_, err = scritto.changes.Exec("DELETE FROM pending_changes WHERE state != 'waiting' AND created_at < unixepoch() - 86400")
	return err
}

func sendJmapChange(scritto *Scritto, client *jmapClient, mailboxes serverMailboxes, change jmapPendingChange) error {
	var update map[string]any
	switch change.kind {
	case SetRead:
		var seen any
		if change.valueAfter == "true" {
			seen = true
		}
		update = map[string]any{"keywords/$seen": seen}
	case MoveToMailbox:
		target, found := mailboxes[change.valueAfter]
		if !found {
			return changeRefusedError(fmt.Sprintf("The server has no mailbox for %s.", change.valueAfter))
		}
		update = map[string]any{"mailboxIds": map[string]any{target: true}}
	default:
		return nil
	}
	emailID, err := findEmailID(scritto, client, change)
	if err != nil || emailID == "" {
		return err
	}
	answer, err := client.call("Email/set", map[string]any{"update": map[string]any{emailID: update}})
	if err != nil {
		return err
	}
	if refusal := jsonString(jsonAt(answer, "notUpdated", emailID, "type")); refusal != "" {
		return changeRefusedError("The server refused the change: " + refusal)
	}
	return nil
}

// findEmailID: a message sent from Scritto is only known by its Message-ID until the next pass.
func findEmailID(scritto *Scritto, client *jmapClient, change jmapPendingChange) (string, error) {
	if change.serverEmailID != nil {
		return *change.serverEmailID, nil
	}
	if change.messageIDHeader == "" {
		return "", nil
	}
	answer, err := client.call("Email/query", map[string]any{
		"filter": map[string]any{"header": []string{"Message-ID", "<" + change.messageIDHeader + ">"}},
	})
	if err != nil {
		return "", err
	}
	emailID := jsonString(jsonAt(answer, "ids", 0))
	if emailID == "" {
		return "", nil
	}
	_, err = scritto.changes.Exec("UPDATE messages SET server_email_id = ?2 WHERE id = ?1", change.messageID, emailID)
	return emailID, err
}

// changedEmailIDs are the emails created or updated since the saved state, the ones destroyed,
// and the new state. canTell is false when there is no saved state or the server can't tell.
func changedEmailIDs(client *jmapClient, savedState string) (changedIDs []string, destroyedIDs []string, state string, canTell bool, err error) {
	if savedState == "" {
		return nil, nil, "", false, nil
	}
	state = savedState
	for {
		answer, callError := client.call("Email/changes", map[string]any{"sinceState": state})
		if callError != nil {
			return nil, nil, "", false, nil
		}
		changedIDs = append(changedIDs, jsonTexts(jsonAt(answer, "created"))...)
		changedIDs = append(changedIDs, jsonTexts(jsonAt(answer, "updated"))...)
		destroyedIDs = append(destroyedIDs, jsonTexts(jsonAt(answer, "destroyed"))...)
		state = jsonString(jsonAt(answer, "newState"))
		if jsonAt(answer, "hasMoreChanges") != true {
			return changedIDs, destroyedIDs, state, true, nil
		}
	}
}

func everyEmailID(client *jmapClient, mailboxes serverMailboxes) ([]string, error) {
	var inAnyMailbox []any
	for _, id := range mailboxes {
		inAnyMailbox = append(inAnyMailbox, map[string]any{"inMailbox": id})
	}
	emailIDs := []string{}
	for {
		answer, err := client.call("Email/query", map[string]any{
			"filter":   map[string]any{"operator": "OR", "conditions": inAnyMailbox},
			"sort":     []any{map[string]any{"property": "receivedAt", "isAscending": false}},
			"position": len(emailIDs),
			"limit":    emailsPerQuery,
		})
		if err != nil {
			return nil, err
		}
		page := jsonTexts(jsonAt(answer, "ids"))
		emailIDs = append(emailIDs, page...)
		if len(page) < emailsPerQuery {
			return emailIDs, nil
		}
	}
}

// noteJmapMessagesThatLeft: mail deleted on the server stays in Scritto; if it was in the inbox, it is archived.
func noteJmapMessagesThatLeft(runner sqlRunner, accountID string, destroyedIDs []string) error {
	for _, emailID := range destroyedIDs {
		if _, err := runner.Exec(`UPDATE messages SET server_email_id = NULL,
                    mailbox = CASE WHEN mailbox = 'inbox' THEN 'archive' ELSE mailbox END
             WHERE account_id = ?1 AND server_email_id = ?2
               AND NOT EXISTS (SELECT 1 FROM pending_changes WHERE target = messages.id AND state = 'waiting')`,
			accountID, emailID); err != nil {
			return err
		}
	}
	return nil
}

func saveJmapNewMessagesAndReadStates(scritto *Scritto, accountID string, client *jmapClient, mailboxes serverMailboxes, emailIDs []string) error {
	for _, ids := range slices.Collect(slices.Chunk(emailIDs, emailsPerGet)) {
		answer, err := client.call("Email/get", map[string]any{"ids": ids, "properties": jmapEmailProperties})
		if err != nil {
			return err
		}
		for _, email := range jsonList(jsonAt(answer, "list")) {
			if err := saveEmail(scritto, accountID, client, mailboxes, email); err != nil {
				return err
			}
		}
		scritto.announceChange()
	}
	return nil
}

// saveEmail updates the mailbox and read state of a known message, or downloads a new one.
func saveEmail(scritto *Scritto, accountID string, client *jmapClient, mailboxes serverMailboxes, email any) error {
	if jsonAt(email, "keywords", "$draft") == true {
		return nil
	}
	emailID := jsonString(jsonAt(email, "id"))
	isRead := jsonAt(email, "keywords", "$seen") == true
	mailbox, found := mailboxOfEmail(mailboxes, jsonAt(email, "mailboxIds"))
	if !found {
		return nil
	}
	messageIDHeader := jsonString(jsonAt(email, "messageId", 0))
	knownMessageID, err := findKnownMessage(scritto.changes, accountID, emailID, messageIDHeader)
	if err != nil {
		return err
	}
	if knownMessageID != "" {
		_, err := scritto.changes.Exec(`UPDATE messages SET server_email_id = ?2, mailbox = ?3, is_read = ?4
             WHERE id = ?1
               AND NOT EXISTS (SELECT 1 FROM pending_changes WHERE target = ?1 AND state = 'waiting')`,
			knownMessageID, emailID, mailbox, isRead)
		return err
	}
	rawMessage, err := client.downloadMessage(jsonString(jsonAt(email, "blobId")))
	if err != nil {
		return err
	}
	// One without any header isn't an email, and must not stop the others.
	if _, isEmail := mailmessage.Parse(rawMessage); !isEmail {
		return nil
	}
	return inTransaction(scritto.changes, func(transaction *sql.Tx) error {
		messageID, err := saveNewMessage(transaction, scritto.savedMessages.folder, newMessage{accountID: accountID, mailbox: mailbox, rawMessage: rawMessage, isRead: isRead})
		if err != nil {
			return err
		}
		_, err = transaction.Exec("UPDATE messages SET server_email_id = ?2 WHERE id = ?1", messageID, emailID)
		return err
	})
}

// findKnownMessage finds it by the server's email id, or by Message-ID for mail Scritto sent itself.
func findKnownMessage(runner sqlRunner, accountID string, emailID string, messageIDHeader string) (string, error) {
	var messageID string
	found, err := queryOptional(runner, "SELECT id FROM messages WHERE account_id = ?1 AND server_email_id = ?2", []any{accountID, emailID}, &messageID)
	if err != nil || found {
		return messageID, err
	}
	return findSavedMessage(runner, accountID, messageIDHeader)
}

// mailboxOfEmail: an email can be in several mailboxes; the inbox wins, then Sent, Trash,
// Spam and Archive. Mail only in other mailboxes counts as archived.
func mailboxOfEmail(mailboxes serverMailboxes, mailboxIDs any) (string, bool) {
	ids, _ := mailboxIDs.(map[string]any)
	for _, mailbox := range jmapMailboxOrder {
		if id, found := mailboxes[mailbox]; found && ids[id] == true {
			return mailbox, true
		}
	}
	if len(ids) > 0 {
		return "archive", true
	}
	return "", false
}

func jsonTexts(list any) []string {
	var texts []string
	for _, item := range jsonList(list) {
		if text, isText := item.(string); isText {
			texts = append(texts, text)
		}
	}
	return texts
}

// sendJmapEmail sends through the server: the email goes into Sent first, then is submitted.
// If the server won't send it, the copy in Sent is taken away again.
func sendJmapEmail(client *jmapClient, email mailmessage.OutgoingEmail) error {
	sender := email.From.Address
	var recipients []any
	for _, recipient := range email.EnvelopeRecipients() {
		recipients = append(recipients, map[string]any{"email": recipient})
	}
	identities, err := client.call("Identity/get", map[string]any{"ids": nil})
	if err != nil {
		return err
	}
	identityList := jsonList(jsonAt(identities, "list"))
	if len(identityList) == 0 {
		return errors.New("The server has no address to send from.")
	}
	identity := identityList[0]
	for _, candidate := range identityList {
		if strings.EqualFold(jsonString(jsonAt(candidate, "email")), sender) {
			identity = candidate
			break
		}
	}
	mailboxes, err := findJmapFolders(client)
	if err != nil {
		return err
	}
	sentMailbox, found := mailboxes["sent"]
	if !found {
		return errors.New("The server has no Sent mailbox.")
	}
	blobID, err := client.uploadMessage(email.Formatted())
	if err != nil {
		return err
	}
	imported, err := client.call("Email/import", map[string]any{"emails": map[string]any{"sent": map[string]any{
		"blobId":     blobID,
		"mailboxIds": map[string]any{sentMailbox: true},
		"keywords":   map[string]any{"$seen": true},
	}}})
	if err != nil {
		return err
	}
	emailID := jsonString(jsonAt(imported, "created", "sent", "id"))
	if emailID == "" {
		return errors.New("The server didn't keep the email.")
	}
	submitted, err := client.call("EmailSubmission/set", map[string]any{"create": map[string]any{"send": map[string]any{
		"identityId": jsonAt(identity, "id"),
		"emailId":    emailID,
		"envelope":   map[string]any{"mailFrom": map[string]any{"email": sender}, "rcptTo": recipients},
	}}})
	if err != nil {
		return err
	}
	if refusal, isRefused := jsonAt(submitted, "notCreated", "send").(map[string]any); isRefused {
		if _, err := client.call("Email/set", map[string]any{"destroy": []string{emailID}}); err != nil {
			return err
		}
		reason := jsonString(refusal["description"])
		if reason == "" {
			reason = jsonString(refusal["type"])
		}
		if reason == "" {
			reason = "unknown reason"
		}
		return fmt.Errorf("The server didn't send it: %s", reason)
	}
	return nil
}
