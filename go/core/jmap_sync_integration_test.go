package core

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

type jmapSyncSetup struct {
	mailSyncSetup
	jmapServer *fakeJmapServer
}

func signedInToFastmail(t *testing.T) jmapSyncSetup {
	server := startFakeJmapServer(t)
	scritto := must[*Scritto](t)(OpenScritto(filepath.Join(t.TempDir(), "profile")))
	scritto.KeepPasswordsInMemory()
	accountID := must[string](t)(scritto.AddTestJmapAccount(server.sessionAddress, "me@example.com", fakeJmapToken))
	setup := jmapSyncSetup{mailSyncSetup: mailSyncSetup{t: t, scritto: scritto, accountID: accountID}, jmapServer: server}
	setup.perform(UserAction{Type: "allowSender", SenderAddress: "anna@example.com"})
	return setup
}

// inboxRows are the inbox's subjects in alphabetical order (the fake server gives all mail the
// same date), each followed by " (unread)" when it is.
func (setup jmapSyncSetup) inboxRows() string {
	inbox := must[InboxScreen](setup.t)(setup.scritto.ReadInboxScreen(InboxFilters{}, 0, 100))
	rows := []string{}
	for _, row := range inbox.Rows {
		if row.IsUnread {
			rows = append(rows, row.Subject+" (unread)")
		} else {
			rows = append(rows, row.Subject)
		}
	}
	slices.Sort(rows)
	return strings.Join(rows, ", ")
}

func TestJmapMailInTheInboxAppearsAndMailElsewhereDoesNot(t *testing.T) {
	setup := signedInToFastmail(t)
	setup.jmapServer.deliver("inbox", "dinner@example.com", "Dinner on Friday")
	setup.jmapServer.deliver("receipts", "receipt@example.com", "Your receipt")
	setup.sync()
	expectEqual(t, setup.inboxRows(), "Dinner on Friday (unread)")
}

func TestJmapNewMailAndChangesMadeInOtherAppsArriveOnTheNextPass(t *testing.T) {
	setup := signedInToFastmail(t)
	setup.jmapServer.deliver("inbox", "dinner@example.com", "Dinner on Friday")
	setup.jmapServer.deliver("inbox", "report@example.com", "Monthly report")
	setup.sync()

	setup.jmapServer.readEmail("dinner@example.com")
	setup.jmapServer.moveEmail("report@example.com", "archive")
	setup.jmapServer.deliver("inbox", "trip@example.com", "Trip to Turin")
	setup.sync()

	expectEqual(t, setup.inboxRows(), "Dinner on Friday, Trip to Turin (unread)")
}

func TestJmapMailDeletedOnTheServerStaysInScrittoAsArchived(t *testing.T) {
	setup := signedInToFastmail(t)
	setup.jmapServer.deliver("inbox", "dinner@example.com", "Dinner on Friday")
	setup.sync()

	setup.jmapServer.deleteEmail("dinner@example.com")
	setup.sync()

	expectEqual(t, setup.inboxRows(), "")
	expectEqual(t, len(setup.found("Dinner").Rows), 1)
}

func TestJmapReadingAndArchivingInScrittoReachTheServer(t *testing.T) {
	setup := signedInToFastmail(t)
	setup.jmapServer.deliver("inbox", "dinner@example.com", "Dinner on Friday")
	setup.sync()

	conversationID := setup.conversationWithSubject("Dinner")
	setup.perform(UserAction{Type: "markConversationAsRead", ConversationID: conversationID})
	setup.perform(UserAction{Type: "archiveConversation", ConversationID: conversationID})
	setup.sync()

	expectEqual(t, setup.jmapServer.isRead("dinner@example.com"), true)
	expectEqual(t, strings.Join(setup.jmapServer.mailboxesOf("dinner@example.com"), ","), "archive")
	expectEqual(t, setup.inboxRows(), "")
}

func TestJmapChangesWaitWhileTheServerIsInTrouble(t *testing.T) {
	for _, trouble := range []string{"status", "unavailable"} {
		setup := signedInToFastmail(t)
		setup.jmapServer.deliver("inbox", "dinner@example.com", "Dinner on Friday")
		setup.sync()
		setup.perform(UserAction{Type: "archiveConversation", ConversationID: setup.conversationWithSubject("Dinner")})

		setup.jmapServer.setTrouble(trouble)
		client := must[*jmapClient](t)(setup.scritto.connectToJmapServer(context.Background(), setup.accountID))
		mailboxes := serverMailboxes{"inbox": "inbox", "archive": "archive"}
		for range mostAttemptsPerChange + 1 {
			expectEqual(t, sendJmapPendingChanges(setup.scritto, setup.accountID, client, mailboxes) != nil, true)
		}
		setup.jmapServer.setTrouble("")
		setup.sync()

		expectEqual(t, strings.Join(setup.jmapServer.mailboxesOf("dinner@example.com"), ","), "archive")
		expectEqual(t, setup.inboxRows(), "")
	}
}

func TestJmapAChangeTheServerRefusesIsGivenUpWithoutStoppingTheSync(t *testing.T) {
	setup := signedInToFastmail(t)
	setup.jmapServer.deliver("inbox", "dinner@example.com", "Dinner on Friday")
	setup.sync()
	setup.addMoveNobodyCanMake()
	setup.jmapServer.deliver("inbox", "trip@example.com", "Trip to Turin")
	setup.sync()
	expectEqual(t, setup.inboxRows(), "Dinner on Friday (unread), Trip to Turin (unread)")
	setup.expectGivenUp("The server has no mailbox for nowhere.")
}

func TestJmapAMessageWithoutHeadersDoesNotStopTheOthers(t *testing.T) {
	setup := signedInToFastmail(t)
	setup.jmapServer.store("no headers at all", "inbox", false)
	setup.jmapServer.deliver("inbox", "dinner@example.com", "Dinner on Friday")
	setup.sync()
	setup.sync()
	expectEqual(t, setup.inboxRows(), "Dinner on Friday (unread)")
}

func TestJmapSendingSubmitsTheEmailAndKeepsOneCopyInSent(t *testing.T) {
	setup := signedInToFastmail(t)
	setup.sync()
	draftID := must[string](t)(setup.scritto.StartDraft(NewDraft{Type: "new"}))
	draft := must[*DraftScreen](t)(setup.scritto.ReadDraftScreen(draftID))
	if err := setup.scritto.SaveDraft(draftID, DraftChanges{SenderAddressID: draft.SenderAddressID,
		To: "Anna Ferri <anna@example.com>", Bcc: "marco@example.com", Subject: "Lunch on Friday", Body: "Shall we?"}); err != nil {
		t.Fatal(err)
	}

	setup.perform(UserAction{Type: "sendDraft", DraftID: draftID})
	if err := setup.scritto.SendOutboxWithoutWaiting(context.Background()); err != nil {
		t.Fatal(err)
	}
	setup.sync()

	submissions := setup.jmapServer.sentSubmissions()
	expectEqual(t, len(submissions), 1)
	expectEqual(t, slices.Equal(submissions[0].recipients, []string{"anna@example.com", "marco@example.com"}), true)
	expectEqual(t, strings.Contains(submissions[0].raw, "Subject: Lunch on Friday"), true)
	expectEqual(t, len(setup.jmapServer.emailsIn("sent")), 1)
	conversation := must[*ConversationScreen](t)(setup.scritto.ReadConversationScreen(setup.conversationWithSubject("Lunch"), nil))
	expectEqual(t, len(conversation.Messages), 1)
}
