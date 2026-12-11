package core

import (
	"bufio"
	"context"
	"encoding/base64"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"
)

type receivedEmail struct {
	recipients []string
	data       string
}

// fakeSMTPServer takes mail after a sign-in with the test password and keeps what it received.
type fakeSMTPServer struct {
	port     int
	lock     sync.Mutex
	received []receivedEmail
}

func startFakeSMTPServer(t *testing.T) *fakeSMTPServer {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	server := &fakeSMTPServer{port: listener.Addr().(*net.TCPAddr).Port}
	go func() {
		for {
			connection, err := listener.Accept()
			if err != nil {
				return
			}
			go server.serve(connection)
		}
	}()
	return server
}

func (server *fakeSMTPServer) receivedEmails() []receivedEmail {
	server.lock.Lock()
	defer server.lock.Unlock()
	return append([]receivedEmail{}, server.received...)
}

func (server *fakeSMTPServer) serve(connection net.Conn) {
	defer connection.Close()
	lines := bufio.NewScanner(connection)
	write := func(text string) { connection.Write([]byte(text)) }
	var recipients []string
	write("220 fake smtp server ready\r\n")
	for lines.Scan() {
		line := lines.Text()
		fields := strings.Fields(line)
		command := ""
		if len(fields) > 0 {
			command = strings.ToUpper(fields[0])
		}
		switch command {
		case "EHLO":
			write("250-fake smtp server\r\n250 AUTH PLAIN LOGIN\r\n")
		case "AUTH":
			credentials := []byte{}
			if len(fields) > 2 {
				credentials, _ = base64.StdEncoding.DecodeString(fields[2])
			}
			parts := strings.Split(string(credentials), "\x00")
			if len(parts) > 2 && parts[2] == fakeMailPassword {
				write("235 signed in\r\n")
			} else {
				write("535 wrong password\r\n")
			}
		case "RCPT":
			_, rest, _ := strings.Cut(line, "<")
			address, _, _ := strings.Cut(rest, ">")
			recipients = append(recipients, address)
			write("250 ok\r\n")
		case "DATA":
			write("354 go ahead\r\n")
			var data strings.Builder
			for lines.Scan() {
				dataLine := lines.Text()
				if dataLine == "." {
					break
				}
				data.WriteString(strings.TrimPrefix(dataLine, ".") + "\r\n")
			}
			server.lock.Lock()
			server.received = append(server.received, receivedEmail{recipients: recipients, data: data.String()})
			server.lock.Unlock()
			recipients = nil
			write("250 queued\r\n")
		case "QUIT":
			write("221 bye\r\n")
			return
		default:
			write("250 ok\r\n")
		}
	}
}

type sendingSetup struct {
	t          *testing.T
	scritto    *Scritto
	mailServer *fakeMailServer
	smtpServer *fakeSMTPServer
	accountID  string
}

// signedInWith makes screens pretend it's four days from now, so follow-ups after three days are due.
func signedInWith(t *testing.T, password string) sendingSetup {
	mailServer := startFakeMailServer(t, false)
	smtpServer := startFakeSMTPServer(t)
	scritto := must[*Scritto](t)(OpenScritto(filepath.Join(t.TempDir(), "profile")))
	scritto.KeepPasswordsInMemory()
	scritto.PretendTheTimeIs(time.Now().AddDate(0, 0, 4))
	accountID := must[string](t)(scritto.AddTestAccount(mailServer.port, smtpServer.port, "me@example.com", password))
	scritto.SyncAccountOnce(context.Background(), accountID)
	return sendingSetup{t: t, scritto: scritto, mailServer: mailServer, smtpServer: smtpServer, accountID: accountID}
}

func (setup sendingSetup) write(draftID string, to string, subject string, body string, followUpAfterDays int) {
	t := setup.t
	draft := must[*DraftScreen](t)(setup.scritto.ReadDraftScreen(draftID))
	if err := setup.scritto.SaveDraft(draftID, DraftChanges{SenderAddressID: draft.SenderAddressID, To: to,
		Subject: subject, Body: body, FollowUpAfterDays: followUpAfterDays}); err != nil {
		t.Fatal(err)
	}
}

func (setup sendingSetup) pressSend(draftID string) {
	if _, err := setup.scritto.PerformUserAction(UserAction{Type: "sendDraft", DraftID: draftID}); err != nil {
		setup.t.Fatal(err)
	}
}

func (setup sendingSetup) send(draftID string) {
	setup.pressSend(draftID)
	if err := setup.scritto.SendOutboxWithoutWaiting(context.Background()); err != nil {
		setup.t.Fatal(err)
	}
}

func (setup sendingSetup) conversationAbout(subject string) string {
	return must[InboxScreen](setup.t)(setup.scritto.ReadInboxScreen(InboxFilters{SearchText: subject}, 0, 1)).Rows[0].ConversationID
}

func (setup sendingSetup) firstMessageIDOf(subject string) string {
	conversation := must[*ConversationScreen](setup.t)(setup.scritto.ReadConversationScreen(setup.conversationAbout(subject), nil))
	return conversation.Messages[0].MessageID
}

func (setup sendingSetup) receiveDinnerEmail() string {
	setup.mailServer.deliver("INBOX", "dinner@example.com", "Dinner on Friday")
	if err := setup.scritto.SyncAccountOnce(context.Background(), setup.accountID); err != nil {
		setup.t.Fatal(err)
	}
	return setup.firstMessageIDOf("dinner")
}

func TestANewEmailIsSentAndKeptInSentOnTheServerToo(t *testing.T) {
	setup := signedInWith(t, fakeMailPassword)
	draftID := must[string](t)(setup.scritto.StartDraft(NewDraft{Type: "new"}))
	setup.write(draftID, "Anna Ferri <anna@example.com>", "Lunch on Friday", "Shall we?", 0)
	setup.send(draftID)

	received := setup.smtpServer.receivedEmails()
	expectEqual(t, len(received), 1)
	expectEqual(t, strings.Join(received[0].recipients, ","), "anna@example.com")
	expectEqual(t, strings.Contains(received[0].data, "Subject: Lunch on Friday"), true)
	messageIDHeader := regexp.MustCompile(`Message-ID: <([^>]*)>`).FindStringSubmatch(received[0].data)[1]
	expectEqual(t, setup.mailServer.foldersOf(messageIDHeader), "Sent")
	expectEqual(t, must[*DraftScreen](t)(setup.scritto.ReadDraftScreen(draftID)) == nil, true)
}

func TestAReplyQuotesTheOriginalAndContinuesItsConversation(t *testing.T) {
	setup := signedInWith(t, fakeMailPassword)
	originalID := setup.receiveDinnerEmail()
	draftID := must[string](t)(setup.scritto.StartDraft(NewDraft{Type: "reply", MessageID: originalID}))
	draft := must[*DraftScreen](t)(setup.scritto.ReadDraftScreen(draftID))
	expectEqual(t, draft.To, "Anna Ferri <anna@example.com>")
	expectEqual(t, draft.Subject, "Re: Dinner on Friday")
	expectEqual(t, strings.Contains(draft.Body, "Anna Ferri wrote:\n> Hello!"), true)
	conversationID := setup.conversationAbout("dinner")
	setup.write(draftID, draft.To, draft.Subject, "See you there\n"+draft.Below, 0)

	setup.pressSend(draftID)
	sending := must[*ConversationScreen](t)(setup.scritto.ReadConversationScreen(conversationID, nil))
	expectEqual(t, len(sending.Outgoing), 1)
	expectEqual(t, sending.Outgoing[0].Preview, "See you there")
	expectEqual(t, sending.Outgoing[0].Problem, "")
	if err := setup.scritto.SendOutboxWithoutWaiting(context.Background()); err != nil {
		t.Fatal(err)
	}

	received := setup.smtpServer.receivedEmails()
	expectEqual(t, strings.Contains(received[0].data, "In-Reply-To: <dinner@example.com>"), true)
	conversation := must[*ConversationScreen](t)(setup.scritto.ReadConversationScreen(conversationID, nil))
	expectEqual(t, len(conversation.Messages), 2)
	expectEqual(t, conversation.Messages[1].SenderName, "Me")
	expectEqual(t, len(conversation.Outgoing), 0)
	lines := conversation.ShownMessage.AddressLines
	expectEqual(t, lines[0].Label, "From")
	expectEqual(t, strings.HasSuffix(lines[0].People[0], "<me@example.com>") || lines[0].People[0] == "me@example.com", true)
	expectEqual(t, lines[1].Label, "To")
	expectEqual(t, strings.Join(lines[1].People, ","), "Anna Ferri <anna@example.com>")
}

func TestAQuickReplyGoesFromTheAddressItWasSentToWithItsStyling(t *testing.T) {
	setup := signedInWith(t, fakeMailPassword)
	originalID := setup.receiveDinnerEmail()
	senders := must[ReplySenders](t)(setup.scritto.ReadReplySenders(originalID))
	expectEqual(t, senders.SenderAddressID, setup.accountID)
	expectEqual(t, len(senders.SenderChoices) > 0, true)

	draftID := must[string](t)(setup.scritto.StartDraft(NewDraft{Type: "reply", MessageID: originalID}))
	if err := setup.scritto.SaveDraftHTML(draftID,
		`<p>See you <strong>there</strong></p><img src="data:image/png;base64,iVBORw0KGgo=" alt="map.png">`); err != nil {
		t.Fatal(err)
	}
	setup.send(draftID)

	data := setup.smtpServer.receivedEmails()[0].data
	for _, part := range []string{"multipart/alternative", "text/plain", "<strong>there</strong>", "multipart/related"} {
		if !strings.Contains(data, part) {
			t.Fatalf("no %s in\n%s", part, data)
		}
	}
	// The picture goes as an inline part, not as a data: URI.
	expectEqual(t, strings.Contains(data, `src=3D"cid:`) || strings.Contains(data, `src="cid:`), true)
	expectEqual(t, strings.Contains(data, "data:image/png"), false)
}

func TestUndoTakesAnEmailOutOfTheOutboxBeforeItLeaves(t *testing.T) {
	setup := signedInWith(t, fakeMailPassword)
	draftID := must[string](t)(setup.scritto.StartDraft(NewDraft{Type: "new"}))
	setup.write(draftID, "anna@example.com", "Lunch", "Shall we?", 0)
	setup.pressSend(draftID)

	undone := must[ActionResult](t)(setup.scritto.PerformUserAction(UserAction{Type: "undoLastAction"}))
	if err := setup.scritto.SendOutboxWithoutWaiting(context.Background()); err != nil {
		t.Fatal(err)
	}
	expectEqual(t, undone.DraftToReopen, draftID)
	expectEqual(t, len(setup.smtpServer.receivedEmails()), 0)
	expectEqual(t, must[*DraftScreen](t)(setup.scritto.ReadDraftScreen(draftID)) != nil, true)
}

func TestAnEmailTheServerRefusesStaysADraftAndShowsOnToday(t *testing.T) {
	setup := signedInWith(t, "wrong")
	draftID := must[string](t)(setup.scritto.StartDraft(NewDraft{Type: "new"}))
	setup.write(draftID, "anna@example.com", "Lunch", "Shall we?", 0)
	setup.send(draftID)

	today := must[TodayScreen](t)(setup.scritto.ReadTodayScreen())
	expectEqual(t, len(today.NotSent), 1)
	expectEqual(t, today.NotSent[0].DraftID, draftID)
	if !strings.Contains(today.NotSent[0].SendProblem, "127.0.0.1") {
		t.Fatalf("problem %q", today.NotSent[0].SendProblem)
	}
}

func TestASentEmailNobodyRepliedToComesBackOnToday(t *testing.T) {
	setup := signedInWith(t, fakeMailPassword)
	draftID := must[string](t)(setup.scritto.StartDraft(NewDraft{Type: "new"}))
	setup.write(draftID, "Anna Ferri <anna@example.com>", "The quote", "Any news?", 3)
	setup.send(draftID)

	today := must[TodayScreen](t)(setup.scritto.ReadTodayScreen())
	expectEqual(t, len(today.NoReplyYet), 1)
	expectEqual(t, today.NoReplyYet[0].Subject, "The quote")
	expectEqual(t, today.NoReplyYet[0].Recipients, "Anna Ferri")
}

func TestAnEmailTheServerTookButScrittoCouldNotKeepIsNotSentAgain(t *testing.T) {
	setup := signedInWith(t, fakeMailPassword)
	draftID := must[string](t)(setup.scritto.StartDraft(NewDraft{Type: "new"}))
	setup.write(draftID, "anna@example.com", "Lunch", "Shall we?", 0)
	savedMessagesFolder := setup.scritto.savedMessages.folder
	if err := os.RemoveAll(savedMessagesFolder); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(savedMessagesFolder, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	setup.send(draftID)
	if err := setup.scritto.SendOutboxWithoutWaiting(context.Background()); err != nil {
		t.Fatal(err)
	}

	expectEqual(t, len(setup.smtpServer.receivedEmails()), 1)
	today := must[TodayScreen](t)(setup.scritto.ReadTodayScreen())
	expectEqual(t, len(today.NotSent), 1)
	expectEqual(t, today.NotSent[0].SendProblem, mayHaveBeenSent)
}

func TestAnEmailStillBeingSentWhenScrittoStopsIsNotSentAgainAtStart(t *testing.T) {
	setup := signedInWith(t, fakeMailPassword)
	draftID := must[string](t)(setup.scritto.StartDraft(NewDraft{Type: "new"}))
	setup.write(draftID, "anna@example.com", "Lunch", "Shall we?", 0)
	setup.pressSend(draftID)
	isClaimed := must[bool](t)(claimDraftToSend(setup.scritto.changes, draftID, time.Now()))
	expectEqual(t, isClaimed, true)

	profileFolder := filepath.Dir(setup.scritto.savedMessages.folder)
	reopened := must[*Scritto](t)(OpenScritto(profileFolder))
	if err := reopened.SendOutboxWithoutWaiting(context.Background()); err != nil {
		t.Fatal(err)
	}

	expectEqual(t, len(setup.smtpServer.receivedEmails()), 0)
	today := must[TodayScreen](t)(reopened.ReadTodayScreen())
	expectEqual(t, today.NotSent[0].SendProblem, mayHaveBeenSent)
}

func TestUndoCanNotTakeBackAnEmailThatIsBeingSent(t *testing.T) {
	setup := signedInWith(t, fakeMailPassword)
	draftID := must[string](t)(setup.scritto.StartDraft(NewDraft{Type: "new"}))
	setup.write(draftID, "anna@example.com", "Lunch", "Shall we?", 0)
	setup.pressSend(draftID)
	must[bool](t)(claimDraftToSend(setup.scritto.changes, draftID, time.Now()))

	undone := must[ActionResult](t)(setup.scritto.PerformUserAction(UserAction{Type: "undoLastAction"}))
	expectEqual(t, undone.DraftToReopen, "")
}

func TestSendFindsAWrongAddressBeforeTheEmailLeavesTheComposer(t *testing.T) {
	setup := signedInWith(t, fakeMailPassword)
	draftID := must[string](t)(setup.scritto.StartDraft(NewDraft{Type: "new"}))
	setup.write(draftID, "anna at example", "Lunch", "Shall we?", 0)

	_, err := setup.scritto.PerformUserAction(UserAction{Type: "sendDraft", DraftID: draftID})
	expectEqual(t, err.Error(), "Check the addresses: anna at example")
	if err := setup.scritto.SendOutboxWithoutWaiting(context.Background()); err != nil {
		t.Fatal(err)
	}
	expectEqual(t, len(setup.smtpServer.receivedEmails()), 0)
}
