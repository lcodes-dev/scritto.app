package core

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestAConversationShownAgainDoesNotReadItsSavedFilesAgain(t *testing.T) {
	database := newMailStoreDatabase(t)
	savedMessages := newSavedMessageFiles(t.TempDir())
	messageID := must[string](t)(saveNewMessage(database, savedMessages.folder, newMessage{accountID: "account", mailbox: "inbox",
		rawMessage: []byte("From: Anna <anna@example.com>\r\nSubject: Lunch\r\nMessage-ID: <lunch@x>\r\n\r\nSee you at one\r\n")}))
	var conversationID, rawMessageFile string
	if err := database.QueryRow("SELECT conversation_id, raw_message_file FROM messages WHERE id = ?1", messageID).
		Scan(&conversationID, &rawMessageFile); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 4, 9, 0, 0, 0, time.UTC)
	first := must[*ConversationScreen](t)(readConversationScreen(database, savedMessages, conversationID, nil, now))
	if err := os.Remove(filepath.Join(savedMessages.folder, rawMessageFile)); err != nil {
		t.Fatal(err)
	}
	again := must[*ConversationScreen](t)(readConversationScreen(database, savedMessages, conversationID, nil, now))
	expectEqual(t, again.ShownMessage.BodyHTML, first.ShownMessage.BodyHTML)
}
