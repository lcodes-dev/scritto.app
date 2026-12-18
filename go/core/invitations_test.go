package core

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"
)

// invitationEmail is Anna's invitation to a review on 10 December 2026 at 15:00 UTC, as a
// calendar app sends it. method is REQUEST or CANCEL; rsvp is TRUE when she asks for an answer.
func invitationEmail(messageID string, method string, sequence int, startHour int, rsvp string) []byte {
	return []byte(fmt.Sprintf("From: Anna Ferri <anna@example.com>\r\nTo: me@example.com\r\nSubject: Design review\r\n"+
		"Date: Thu, 03 Dec 2026 09:00:00 +0000\r\nMessage-ID: <%s>\r\nMIME-Version: 1.0\r\n"+
		"Content-Type: multipart/alternative; boundary=\"b\"\r\n\r\n"+
		"--b\r\nContent-Type: text/plain; charset=utf-8\r\n\r\nLet's look at the new screens.\r\n"+
		"--b\r\nContent-Type: text/calendar; charset=utf-8; method=%s\r\n\r\n"+
		"BEGIN:VCALENDAR\r\nVERSION:2.0\r\nMETHOD:%s\r\nBEGIN:VEVENT\r\nUID:review-42@example.com\r\nSEQUENCE:%d\r\n"+
		"DTSTART:20261210T%02d0000Z\r\nDTEND:20261210T%02d0000Z\r\nSUMMARY:Design review\r\nLOCATION:Room 2\r\n"+
		"ORGANIZER;CN=Anna Ferri:mailto:anna@example.com\r\n"+
		"ATTENDEE;CN=Anna Ferri;PARTSTAT=ACCEPTED:mailto:anna@example.com\r\n"+
		"ATTENDEE;CN=Me;PARTSTAT=NEEDS-ACTION;RSVP=%s:mailto:ME@example.com\r\n"+
		"END:VEVENT\r\nEND:VCALENDAR\r\n--b--\r\n",
		messageID, method, method, sequence, startHour, startHour+1, rsvp))
}

func (setup sendingSetup) receive(raw []byte) {
	setup.mailServer.store("INBOX", raw)
	if err := setup.scritto.SyncAccountOnce(context.Background(), setup.accountID); err != nil {
		setup.t.Fatal(err)
	}
}

func (setup sendingSetup) meetingIn(messageID string) MeetingInEmail {
	t := setup.t
	t.Helper()
	meeting := must[*MeetingInEmail](t)(readMeetingInEmail(setup.scritto.screens, messageID, time.Now()))
	if meeting == nil {
		t.Fatal("the email shows no meeting")
	}
	return *meeting
}

func (setup sendingSetup) messageWithInvitation(method string, sequence int) string {
	var messageID string
	if err := setup.scritto.screens.QueryRow("SELECT message_id FROM invitations WHERE method = ?1 AND sequence = ?2",
		method, sequence).Scan(&messageID); err != nil {
		setup.t.Fatal(err)
	}
	return messageID
}

func (setup sendingSetup) answer(meeting MeetingInEmail, answer string) string {
	confirmation := must[string](setup.t)(setup.scritto.AnswerInvitation(meeting.InvitationID, answer))
	if err := setup.scritto.SendOutboxWithoutWaiting(context.Background()); err != nil {
		setup.t.Fatal(err)
	}
	return confirmation
}

func TestAcceptingAnInvitationPutsItInTheCalendarAndTellsTheOrganizer(t *testing.T) {
	setup := signedInWith(t, fakeMailPassword)
	setup.receive(invitationEmail("review@example.com", "REQUEST", 2, 15, "TRUE"))
	messageID := setup.firstMessageIDOf("review")
	meeting := setup.meetingIn(messageID)
	expectEqual(t, meeting.CanAnswer, true)
	expectEqual(t, meeting.Answer, "")

	expectEqual(t, setup.answer(meeting, "accepted"), "Accepted, reply sent to Anna Ferri")

	meeting = setup.meetingIn(messageID)
	expectEqual(t, meeting.Answer, "accepted")
	expectEqual(t, meeting.IsInCalendar, true)
	received := setup.smtpServer.receivedEmails()
	expectEqual(t, len(received), 1)
	reply := strings.ReplaceAll(received[0].data, "\r\n ", "")
	expectEqual(t, strings.Join(received[0].recipients, ","), "anna@example.com")
	for _, line := range []string{"Subject: Accepted: Design review", "Content-Type: text/calendar; method=REPLY",
		"METHOD:REPLY", "UID:review-42@example.com", "SEQUENCE:2", "DTSTART:20261210T150000Z",
		"ORGANIZER;CN=Anna Ferri:mailto:anna@example.com", "ATTENDEE;PARTSTAT=ACCEPTED"} {
		if !strings.Contains(reply, line) {
			t.Errorf("the reply has no %q:\n%s", line, reply)
		}
	}
	expectEqual(t, strings.Count(reply, "ATTENDEE"), 1)
}

func TestDecliningTakesTheMeetingOutOfTheCalendar(t *testing.T) {
	setup := signedInWith(t, fakeMailPassword)
	setup.receive(invitationEmail("review@example.com", "REQUEST", 0, 15, "TRUE"))
	messageID := setup.firstMessageIDOf("review")
	setup.answer(setup.meetingIn(messageID), "accepted")

	expectEqual(t, setup.answer(setup.meetingIn(messageID), "declined"), "Declined, reply sent to Anna Ferri")

	meeting := setup.meetingIn(messageID)
	expectEqual(t, meeting.Answer, "declined")
	expectEqual(t, meeting.IsInCalendar, false)
	received := setup.smtpServer.receivedEmails()
	expectEqual(t, len(received), 2)
	expectEqual(t, strings.Contains(received[1].data, "PARTSTAT=DECLINED"), true)
}

func TestAnInvitationThatAsksForNoAnswerIsAnsweredOnlyHere(t *testing.T) {
	setup := signedInWith(t, fakeMailPassword)
	setup.receive(invitationEmail("review@example.com", "REQUEST", 0, 15, "FALSE"))

	expectEqual(t, setup.answer(setup.meetingIn(setup.firstMessageIDOf("review")), "tentative"), "Answered maybe")

	expectEqual(t, len(setup.smtpServer.receivedEmails()), 0)
}

func TestAMovedMeetingMovesInTheCalendarAndACancelledOneSaysSo(t *testing.T) {
	setup := signedInWith(t, fakeMailPassword)
	setup.receive(invitationEmail("review@example.com", "REQUEST", 0, 15, "TRUE"))
	accepted := setup.meetingIn(setup.firstMessageIDOf("review"))
	setup.answer(accepted, "accepted")

	accepted = setup.meetingIn(setup.messageWithInvitation("REQUEST", 0))

	setup.receive(invitationEmail("review-moved@example.com", "REQUEST", 1, 16, "TRUE"))
	moved := must[*EventDetail](t)(setup.scritto.ReadEventDetail(accepted.EventID))
	expectEqual(t, moved.Starts, time.Date(2026, 12, 10, 16, 0, 0, 0, time.UTC).In(time.Local).Format("15:04"))
	expectEqual(t, setup.meetingIn(setup.messageWithInvitation("REQUEST", 1)).EventID, accepted.EventID)

	setup.receive(invitationEmail("review-cancelled@example.com", "CANCEL", 2, 16, "TRUE"))
	cancelled := setup.meetingIn(setup.messageWithInvitation("CANCEL", 2))
	expectEqual(t, cancelled.IsCancelled, true)
	expectEqual(t, cancelled.EventID, accepted.EventID)
}
