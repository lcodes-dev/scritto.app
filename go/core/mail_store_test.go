package core

import (
	"database/sql"
	"testing"
)

func testEmail(messageID string, inReplyTo string) []byte {
	replyHeader := ""
	if inReplyTo != "" {
		replyHeader = "In-Reply-To: <" + inReplyTo + ">\r\n"
	}
	return []byte("From: a@example.com\r\nSubject: Plans\r\nMessage-ID: <" + messageID + ">\r\n" + replyHeader + "\r\nHello\r\n")
}

func conversationOf(t *testing.T, database *sql.DB, vaultFolder string, raw []byte) string {
	t.Helper()
	messageID := must[string](t)(saveNewMessage(database, vaultFolder, newMessage{accountID: "account", mailbox: "inbox", rawMessage: raw}))
	var conversationID string
	if err := database.QueryRow("SELECT conversation_id FROM messages WHERE id = ?1", messageID).Scan(&conversationID); err != nil {
		t.Fatal(err)
	}
	return conversationID
}

func newMailStoreDatabase(t *testing.T) *sql.DB {
	database := newTestDatabase(t)
	mustExec(t, database, `INSERT INTO accounts (id, email_address, display_name, provider, color, created_at)
                 VALUES ('account', 'me@example.com', 'Me', 'imap', '#000', 0)`)
	return database
}

func TestRepliesJoinTheirConversationInWhateverOrderTheyArrive(t *testing.T) {
	database := newMailStoreDatabase(t)
	folder := t.TempDir()
	reply := conversationOf(t, database, folder, testEmail("reply@x", "original@x"))
	otherReply := conversationOf(t, database, folder, testEmail("other-reply@x", "original@x"))
	original := conversationOf(t, database, folder, testEmail("original@x", ""))
	unrelated := conversationOf(t, database, folder, testEmail("unrelated@x", ""))
	expectEqual(t, reply, original)
	expectEqual(t, otherReply, original)
	if unrelated == original {
		t.Error("unrelated mail joined the conversation")
	}
}

func TestAReplyNamingTwoConversationsJoinsThemIntoOne(t *testing.T) {
	database := newMailStoreDatabase(t)
	folder := t.TempDir()
	first := conversationOf(t, database, folder, testEmail("first@x", ""))
	lateReply := conversationOf(t, database, folder, testEmail("third@x", "second@x"))
	if first == lateReply {
		t.Fatal("started together")
	}
	middle := "From: a@example.com\r\nSubject: Plans\r\nMessage-ID: <second@x>\r\nIn-Reply-To: <first@x>\r\nReferences: <first@x>\r\n\r\nHi\r\n"
	joined := conversationOf(t, database, folder, []byte(middle))
	var distinct int
	database.QueryRow("SELECT count(DISTINCT conversation_id) FROM messages").Scan(&distinct)
	expectEqual(t, distinct, 1)
	var conversations, messagesInIt int
	if err := database.QueryRow("SELECT (SELECT count(*) FROM conversations), message_count FROM conversations WHERE id = ?1", joined).
		Scan(&conversations, &messagesInIt); err != nil {
		t.Fatal(err)
	}
	expectEqual(t, conversations, 1)
	expectEqual(t, messagesInIt, 3)
}

func TestPreviewSkipsQuotedLinesAndCollapsesSpaces(t *testing.T) {
	expectEqual(t, previewOf("Hi Anna,\n\n  sounds   good.\n> old reply\nLorenzo"), "Hi Anna, sounds good. Lorenzo")
}

func TestPreviewsShowTextInsteadOfHTMLCodesAndPadding(t *testing.T) {
	expectEqual(t, previewOf("La tua playlist &amp; il jazz \u200c\u2007&zwnj; &#8199;&zwnj; \u0333 Ascolta"),
		"La tua playlist & il jazz Ascolta")
}

func TestPreviewsStopBeforeQuotedEarlierMail(t *testing.T) {
	expectEqual(t, previewOf("see if it goes back\n\nOn Friday 11 December 2026, 12:45, Sesame Mail - Support wrote:\n> one more"), "see if it goes back")
	expectEqual(t, previewOf("reply again\nIl 10 dic 2026, 22:27 +0100, Sesame <support@sesame.app> ha scritto:\n> ok"), "reply again")
	expectEqual(t, previewOf("Thanks\n-----Original Message-----\nFrom: Anna"), "Thanks")
	expectEqual(t, previewOf("On my way, see you at eight"), "On my way, see you at eight")
}
