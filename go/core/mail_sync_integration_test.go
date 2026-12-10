package core

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type mailSyncSetup struct {
	t         *testing.T
	scritto   *Scritto
	server    *fakeMailServer
	accountID string
}

func signedInToFakeServer(t *testing.T, actsLikeGmail bool) mailSyncSetup {
	server := startFakeMailServer(t, actsLikeGmail)
	scritto := must[*Scritto](t)(OpenScritto(filepath.Join(t.TempDir(), "profile")))
	scritto.KeepPasswordsInMemory()
	accountID := must[string](t)(scritto.AddTestAccount(server.port, 0, "me@example.com", fakeMailPassword))
	setup := mailSyncSetup{t: t, scritto: scritto, server: server, accountID: accountID}
	setup.perform(UserAction{Type: "allowSender", SenderAddress: "anna@example.com"})
	return setup
}

func (setup mailSyncSetup) sync() {
	setup.t.Helper()
	if err := setup.scritto.SyncAccountOnce(context.Background(), setup.accountID); err != nil {
		setup.t.Fatal(err)
	}
}

func (setup mailSyncSetup) inboxSubjects() string {
	inbox := must[InboxScreen](setup.t)(setup.scritto.ReadInboxScreen(InboxFilters{}, 0, 100))
	subjects := []string{}
	for _, row := range inbox.Rows {
		subjects = append(subjects, row.Subject)
	}
	return strings.Join(subjects, ",")
}

func (setup mailSyncSetup) found(search string) InboxScreen {
	return must[InboxScreen](setup.t)(setup.scritto.ReadInboxScreen(InboxFilters{SearchText: search}, 0, 10))
}

func (setup mailSyncSetup) conversationWithSubject(subject string) string {
	return setup.found(subject).Rows[0].ConversationID
}

func (setup mailSyncSetup) perform(action UserAction) {
	setup.t.Helper()
	if _, err := setup.scritto.PerformUserAction(action); err != nil {
		setup.t.Fatal(err)
	}
}

func TestNewMailOnTheServerAppearsInTheInbox(t *testing.T) {
	setup := signedInToFakeServer(t, false)
	setup.server.deliver("INBOX", "first@example.com", "Dinner on Friday")
	setup.server.deliver("Archive", "old@example.com", "Old news")
	setup.sync()
	expectEqual(t, setup.inboxSubjects(), "Dinner on Friday")
}

func TestArchivingInScrittoMovesTheMessageOnTheServer(t *testing.T) {
	setup := signedInToFakeServer(t, false)
	setup.server.deliver("INBOX", "first@example.com", "Dinner on Friday")
	setup.sync()
	setup.perform(UserAction{Type: "archiveConversation", ConversationID: setup.conversationWithSubject("Dinner")})
	setup.sync()
	expectEqual(t, setup.server.foldersOf("first@example.com"), "Archive")
	expectEqual(t, setup.inboxSubjects(), "")
}

func TestReadingInScrittoMarksTheMessageReadOnTheServer(t *testing.T) {
	setup := signedInToFakeServer(t, false)
	setup.server.deliver("INBOX", "first@example.com", "Dinner on Friday")
	setup.sync()
	setup.perform(UserAction{Type: "openConversation", ConversationID: setup.conversationWithSubject("Dinner")})
	setup.sync()
	expectEqual(t, setup.server.isRead("first@example.com"), true)
}

func TestReadingOnAnotherDeviceMarksTheConversationReadInScritto(t *testing.T) {
	setup := signedInToFakeServer(t, false)
	setup.server.deliver("INBOX", "first@example.com", "Dinner on Friday")
	setup.sync()
	setup.server.setRead("first@example.com", true)
	setup.sync()
	inbox := must[InboxScreen](t)(setup.scritto.ReadInboxScreen(InboxFilters{}, 0, 10))
	expectEqual(t, inbox.Rows[0].IsUnread, false)
}

func TestAMessageMovedToTheTrashElsewhereFollowsInOneSync(t *testing.T) {
	setup := signedInToFakeServer(t, false)
	setup.server.deliver("INBOX", "first@example.com", "Dinner on Friday")
	setup.sync()
	setup.server.moveMessage("first@example.com", "INBOX", "Trash")
	setup.sync()
	expectEqual(t, setup.inboxSubjects(), "")
	expectEqual(t, setup.found("dinner").ConversationCount, 0)
}

func TestMailDeletedOnTheServerStaysInScritto(t *testing.T) {
	setup := signedInToFakeServer(t, false)
	setup.server.deliver("Archive", "old@example.com", "Old news")
	setup.sync()
	setup.server.moveMessage("old@example.com", "Archive", "Gone")
	setup.sync()
	conversation := must[*ConversationScreen](t)(setup.scritto.ReadConversationScreen(setup.conversationWithSubject("old news"), nil))
	expectEqual(t, strings.Contains(conversation.ShownMessage.BodyHTML, "Hello!"), true)
}

func TestAChangeMadeWhileOfflineIsSentAtTheNextSync(t *testing.T) {
	setup := signedInToFakeServer(t, false)
	setup.server.deliver("INBOX", "first@example.com", "Dinner on Friday")
	setup.sync()
	setup.perform(UserAction{Type: "moveConversationToTrash", ConversationID: setup.conversationWithSubject("Dinner")})
	expectEqual(t, setup.server.foldersOf("first@example.com"), "INBOX")
	setup.sync()
	expectEqual(t, setup.server.foldersOf("first@example.com"), "Trash")
}

func TestUndoAfterTheChangeWasSentMovesTheMessageBackOnTheServer(t *testing.T) {
	setup := signedInToFakeServer(t, false)
	setup.server.deliver("INBOX", "first@example.com", "Dinner on Friday")
	setup.sync()
	setup.perform(UserAction{Type: "archiveConversation", ConversationID: setup.conversationWithSubject("Dinner")})
	setup.sync()
	setup.perform(UserAction{Type: "undoLastAction"})
	setup.sync()
	expectEqual(t, setup.server.foldersOf("first@example.com"), "INBOX")
	expectEqual(t, setup.inboxSubjects(), "Dinner on Friday")
}

func TestGmailArchivingKeepsTheMessageInAllMail(t *testing.T) {
	setup := signedInToFakeServer(t, true)
	setup.server.deliver("INBOX", "first@example.com", "Dinner on Friday")
	setup.sync()
	expectEqual(t, setup.inboxSubjects(), "Dinner on Friday")
	setup.perform(UserAction{Type: "archiveConversation", ConversationID: setup.conversationWithSubject("Dinner")})
	setup.sync()
	setup.sync()
	expectEqual(t, setup.server.foldersOf("first@example.com"), gmailAllMail)
	expectEqual(t, setup.inboxSubjects(), "")
}

func TestGmailMovingBackToTheInboxAddsTheInboxLabel(t *testing.T) {
	setup := signedInToFakeServer(t, true)
	setup.server.deliver("INBOX", "first@example.com", "Dinner on Friday")
	setup.server.moveMessage("first@example.com", "INBOX", gmailAllMail)
	setup.sync()
	expectEqual(t, setup.inboxSubjects(), "")
	setup.perform(UserAction{Type: "moveConversationToInbox", ConversationID: setup.conversationWithSubject("Dinner")})
	setup.sync()
	expectEqual(t, setup.server.foldersOf("first@example.com"), "INBOX,"+gmailAllMail)
	expectEqual(t, setup.inboxSubjects(), "Dinner on Friday")
}

func TestGmailMailInTheInboxAndAllMailIsSavedOnce(t *testing.T) {
	setup := signedInToFakeServer(t, true)
	setup.server.deliver("INBOX", "first@example.com", "Dinner on Friday")
	setup.server.deliver("[Gmail]/Sent Mail", "reply@example.com", "Re: Dinner on Friday")
	setup.sync()
	setup.sync()
	expectEqual(t, setup.found("dinner").ConversationCount, 2)
	expectEqual(t, setup.inboxSubjects(), "Dinner on Friday")
}

func TestAWrongPasswordIsReported(t *testing.T) {
	server := startFakeMailServer(t, false)
	scritto := must[*Scritto](t)(OpenScritto(filepath.Join(t.TempDir(), "profile")))
	scritto.KeepPasswordsInMemory()
	accountID := must[string](t)(scritto.AddTestAccount(server.port, 0, "me@example.com", "wrong"))
	err := scritto.SyncAccountOnce(context.Background(), accountID)
	if err == nil || !strings.Contains(err.Error(), "didn't accept") {
		t.Fatalf("error %v", err)
	}
}

func TestWhileSyncingNewMailAndChangesGoBothWaysWithoutAsking(t *testing.T) {
	setup := signedInToFakeServer(t, false)
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	if err := setup.scritto.StartSyncing(ctx); err != nil {
		t.Fatal(err)
	}
	setup.server.deliver("INBOX", "first@example.com", "Dinner on Friday")
	waitUntil(t, func() bool { return setup.inboxSubjects() == "Dinner on Friday" })
	setup.perform(UserAction{Type: "archiveConversation", ConversationID: setup.conversationWithSubject("Dinner")})
	waitUntil(t, func() bool { return setup.server.foldersOf("first@example.com") == "Archive" })
}

func waitUntil(t *testing.T, condition func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for !condition() {
		if time.Now().After(deadline) {
			t.Fatal("waited too long")
		}
		time.Sleep(20 * time.Millisecond)
	}
}
