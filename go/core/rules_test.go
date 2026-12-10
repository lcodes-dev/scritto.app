package core

import (
	"database/sql"
	"testing"
)

func newRulesDatabase(t *testing.T) *sql.DB {
	database := newTestDatabase(t)
	mustExec(t, database, `INSERT INTO accounts (id, email_address, display_name, provider, color, created_at)
                 VALUES ('a', 'me@example.com', 'Me', 'demo', '#000', 0)`)
	mustExec(t, database, `INSERT INTO messages (id, account_id, conversation_id, mailbox, message_id_header,
                                       replied_to_message_ids, sender_name, sender_address, recipients,
                                       subject, preview, received_at, raw_message_file)
                 VALUES ('m1', 'a', 'c1', 'inbox', '<1@x>', '', 'Figma', 'news@figma.com', 'Me',
                         'What''s new', '', 0, ''),
                        ('m2', 'a', 'c2', 'inbox', '<2@x>', '', 'Anna', 'anna@example.com', 'Me',
                         'Invoice for November', '', 0, '')`)
	return database
}

func mailboxOf(t *testing.T, database *sql.DB, messageID string) string {
	var mailbox string
	if err := database.QueryRow("SELECT mailbox FROM messages WHERE id = ?1", messageID).Scan(&mailbox); err != nil {
		t.Fatal(err)
	}
	return mailbox
}

func TestANewRuleRunsOnTheInboxAndReadsLikeASentence(t *testing.T) {
	database := newRulesDatabase(t)
	changed := must[int](t)(addRule(database, NewRule{Field: "sender", Contains: "Figma.com ", Action: "archive"}))
	expectEqual(t, changed, 1)
	expectEqual(t, mailboxOf(t, database, "m1"), "archive")
	expectEqual(t, mailboxOf(t, database, "m2"), "inbox")
	screen := must[RulesScreen](t)(readRulesScreen(database))
	expectEqual(t, screen.Rules[0].When, "When the sender contains “figma.com”")
	expectEqual(t, screen.Rules[0].Then, "Archive it")
}

func TestRulesRunOnNewMailAndTheirChangesWaitToSync(t *testing.T) {
	database := newRulesDatabase(t)
	mustExec(t, database, `INSERT INTO rules (id, field, contains, action, created_at)
                 VALUES ('r1', 'subject', 'invoice', 'mark_as_read', 0)`)
	if err := runRulesOnNewMessage(database, "m2"); err != nil {
		t.Fatal(err)
	}
	var isRead bool
	var waiting string
	if err := database.QueryRow("SELECT is_read, (SELECT state FROM pending_changes WHERE target = 'm2') FROM messages WHERE id = 'm2'").
		Scan(&isRead, &waiting); err != nil {
		t.Fatal(err)
	}
	expectEqual(t, isRead, true)
	expectEqual(t, waiting, "waiting")
}
