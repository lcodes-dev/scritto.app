package core

import (
	"strings"
	"testing"
	"time"
)

func spamTestEmail(messageID string, sender string, headers string) []byte {
	return []byte("From: " + sender + "\r\nSubject: Offer " + messageID + "\r\nMessage-ID: <" + messageID + ">\r\n" +
		"Date: Thu, 03 Dec 2026 09:00:00 +0000\r\n" + headers + "\r\nHello\r\n")
}

func TestMailTheServerOrDMARCCallsSpamGoesToSpam(t *testing.T) {
	database := newMailStoreDatabase(t)
	folder := t.TempDir()
	mustExec(t, database, "INSERT INTO people_i_wrote_to (email_address) VALUES ('friend@example.com')")
	mailboxOf := func(raw []byte) string {
		messageID := must[string](t)(saveNewMessage(database, folder, newMessage{accountID: "account", mailbox: "inbox", rawMessage: raw}))
		var mailbox string
		if err := database.QueryRow("SELECT mailbox FROM messages WHERE id = ?1", messageID).Scan(&mailbox); err != nil {
			t.Fatal(err)
		}
		return mailbox
	}
	expectEqual(t, mailboxOf(spamTestEmail("1@x", "deals@shop.example", "X-Spam-Flag: YES\r\n")), "spam")
	expectEqual(t, mailboxOf(spamTestEmail("2@x", "deals@shop.example", "X-Spam-Status: Yes, score=7.1\r\n")), "spam")
	expectEqual(t, mailboxOf(spamTestEmail("3@x", "bank@fake.example",
		"Authentication-Results: mx.example; dmarc=fail (p=REJECT sp=REJECT dis=NONE) header.from=bank.example\r\n")), "spam")
	expectEqual(t, mailboxOf(spamTestEmail("4@x", "news@shop.example", "X-Spam-Status: No, score=0.2\r\n")), "inbox")
	expectEqual(t, mailboxOf(spamTestEmail("5@x", "news@shop.example",
		"Authentication-Results: mx.example; dmarc=fail (p=NONE) header.from=shop.example\r\n")), "inbox")
	expectEqual(t, mailboxOf(spamTestEmail("6@x", "friend@example.com", "X-Spam-Flag: YES\r\n")), "inbox")
}

func TestSpamAndDoneMailAreLeftOutUnlessAskedFor(t *testing.T) {
	database := newMailStoreDatabase(t)
	folder := t.TempDir()
	save := func(messageID string, mailbox string) {
		must[string](t)(saveNewMessage(database, folder, newMessage{accountID: "account", mailbox: mailbox,
			rawMessage: spamTestEmail(messageID, "someone@example.com", "")}))
	}
	save("kept@x", "inbox")
	save("done@x", "archive")
	save("junk@x", "spam")
	now := time.Date(2026, 12, 4, 9, 0, 0, 0, time.UTC)
	subjects := func(filters InboxFilters) string {
		screen := must[InboxScreen](t)(readInboxScreen(database, filters, 0, 10, now))
		var found []string
		for _, row := range screen.Rows {
			found = append(found, row.Subject)
		}
		return strings.Join(found, ",")
	}
	expectEqual(t, subjects(InboxFilters{SearchText: "Offer"}), "Offer kept@x,Offer done@x")
	expectEqual(t, subjects(InboxFilters{ShowsDone: true, SearchText: "Offer"}), "Offer kept@x,Offer done@x")
	expectEqual(t, subjects(InboxFilters{ShowsSpam: true}), "Offer junk@x")
	expectEqual(t, subjects(InboxFilters{ShowsSpam: true, SearchText: "Offer"}), "Offer junk@x")
}

func TestUndoOfNotSpamPutsTheMailBackInSpamAndForgetsTheSender(t *testing.T) {
	setup := signedInToFakeServer(t, false)
	setup.server.deliver("INBOX", "deals@shop.example", "Weekly offers")
	setup.sync()
	conversation := setup.conversationWithSubject("Weekly")
	decision := func() string {
		var found string
		setup.scritto.changes.QueryRow("SELECT coalesce((SELECT decision FROM sender_decisions WHERE sender_or_domain = 'deals@shop.example'), '')").Scan(&found)
		return found
	}
	setup.perform(UserAction{Type: "moveConversationToSpam", ConversationID: conversation})
	setup.perform(UserAction{Type: "markConversationNotSpam", ConversationID: conversation, SenderAddress: "Deals@shop.example"})
	expectEqual(t, setup.inboxSubjects(), "Weekly offers")
	expectEqual(t, decision(), "allowed")
	setup.perform(UserAction{Type: "undoLastAction"})
	expectEqual(t, setup.inboxSubjects(), "")
	expectEqual(t, decision(), "")
}
