package core

import (
	"database/sql"
	"fmt"
	"testing"
	"time"
)

var sortingTestNow = time.Date(2026, 12, 4, 9, 0, 0, 0, time.UTC)

func saveSortingTestEmail(t *testing.T, database *sql.DB, mailbox string, headers string) string {
	t.Helper()
	raw := headers + "Date: Thu, 03 Dec 2026 10:00:00 +0000\r\nMessage-ID: <" + fmt.Sprint(time.Now().UnixNano()) + "@x>\r\n\r\nHello\r\n"
	messageID := must[string](t)(saveNewMessage(database, t.TempDir(), newMessage{accountID: "account", mailbox: mailbox, rawMessage: []byte(raw)}))
	var conversationID string
	if err := database.QueryRow("SELECT conversation_id FROM messages WHERE id = ?1", messageID).Scan(&conversationID); err != nil {
		t.Fatal(err)
	}
	return conversationID
}

// whereItShows is "inbox", the bundle the conversation is in, or "hidden".
func whereItShows(t *testing.T, database *sql.DB, conversationID string) string {
	t.Helper()
	for _, bundle := range []*string{nil, new("newsletters"), new("notifications")} {
		screen := must[InboxScreen](t)(readInboxScreen(database, InboxFilters{Bundle: bundle}, 0, 100, sortingTestNow))
		for _, row := range screen.Rows {
			if row.ConversationID == conversationID {
				if bundle == nil {
					return "inbox"
				}
				return *bundle
			}
		}
	}
	return "hidden"
}

const newsletterHeaders = "From: The Weekly Desk <letters@news.example>\r\nSubject: This week\r\nList-Unsubscribe: <https://news.example/u>\r\n"

func TestDecidingAboutASenderMovesTheirMailAtOnce(t *testing.T) {
	database := newMailStoreDatabase(t)
	newsletter := saveSortingTestEmail(t, database, "inbox", newsletterHeaders)
	expectEqual(t, whereItShows(t, database, newsletter), "newsletters")

	steps := []struct {
		senderOrDomain string
		decision       string
		showsIn        string
	}{
		{"letters@news.example", "allowed", "inbox"},
		{"letters@news.example", "notifications", "notifications"},
		{"letters@news.example", "blocked", "hidden"},
		{"letters@news.example", "", "newsletters"},
		{"@news.example", "blocked", "hidden"},
		{"@news.example", "", "newsletters"},
	}
	for _, step := range steps {
		if err := decideAboutSender(database, step.senderOrDomain, step.decision); err != nil {
			t.Fatal(err)
		}
		if shows := whereItShows(t, database, newsletter); shows != step.showsIn {
			t.Errorf("after %q for %s it shows in %s, want %s", step.decision, step.senderOrDomain, shows, step.showsIn)
		}
	}
}

func TestWritingToASenderTakesTheirMailOutOfItsBundle(t *testing.T) {
	database := newMailStoreDatabase(t)
	newsletter := saveSortingTestEmail(t, database, "inbox", newsletterHeaders)
	expectEqual(t, whereItShows(t, database, newsletter), "newsletters")
	saveSortingTestEmail(t, database, "sent", "From: Me <me@example.com>\r\nTo: letters@news.example\r\nSubject: Question\r\n")
	expectEqual(t, whereItShows(t, database, newsletter), "inbox")
}

func TestAProfileFromBeforeSortedConversationsListsTheSameConversations(t *testing.T) {
	database, err := openDatabase(t.TempDir() + "/old.sqlite")
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	migrations := must[[]string](t)(readMigrations())
	const lastMigrationBeforeSortedConversations = 19
	for _, migration := range migrations[:lastMigrationBeforeSortedConversations] {
		mustExec(t, database, migration)
	}
	mustExec(t, database, fmt.Sprintf("PRAGMA user_version = %d", lastMigrationBeforeSortedConversations))
	mustExec(t, database, `INSERT INTO accounts (id, email_address, display_name, provider, color, created_at)
                 VALUES ('account', 'me@example.com', 'Me', 'imap', '#000', 0)`)
	mustExec(t, database, "INSERT INTO sender_decisions (sender_or_domain, decision) VALUES ('anna@example.com', 'allowed')")
	oldMail := []struct {
		senderAddress string
		bundleGuess   any
	}{{"anna@example.com", nil}, {"anna@example.com", nil}, {"letters@news.example", "newsletters"}}
	for index, mail := range oldMail {
		mustExec(t, database, `INSERT INTO messages (id, account_id, conversation_id, mailbox, message_id_header,
                 replied_to_message_ids, sender_name, sender_address, recipients, recipient_addresses, subject, preview,
                 received_at, is_read, raw_message_file, bundle_guess)
                 VALUES (?1, 'account', ?1, 'inbox', ?1, '', 'Sender', ?2, '', '', 'Subject', '', ?3, 0, '', ?4)`,
			fmt.Sprint("message-", index), mail.senderAddress, sortingTestNow.Add(-time.Hour).Unix(), mail.bundleGuess)
	}
	countBefore := 0
	database.QueryRow("SELECT count(*) FROM conversations").Scan(&countBefore)

	if err := bringSchemaUpToDate(database); err != nil {
		t.Fatal(err)
	}
	inbox := must[InboxScreen](t)(readInboxScreen(database, InboxFilters{}, 0, 100, sortingTestNow))
	newsletters := must[InboxScreen](t)(readInboxScreen(database, InboxFilters{Bundle: new("newsletters")}, 0, 100, sortingTestNow))
	expectEqual(t, countBefore, 3)
	expectEqual(t, len(inbox.Rows), 2)
	expectEqual(t, len(newsletters.Rows), 1)
}
