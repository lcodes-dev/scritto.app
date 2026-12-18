package core

// Calendar invitations that come by email (a text/calendar part, RFC 6047).
// Today shows them under Coming up with + Add until a calendar has the event.
// When the person is among the attendees, the email's card answers the
// invitation: Accept, Maybe or Decline, sent to the organizer as an
// iCalendar REPLY (RFC 5546).

import (
	"database/sql"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"scritto/mailmessage"
)

// notInACalendarYet is an SQL condition on an invitation called invitations.
const notInACalendarYet = `
    invitations.uid NOT IN (SELECT uid FROM events WHERE deleted_at IS NULL)
    AND invitations.message_id NOT IN (SELECT from_message_id FROM events WHERE deleted_at IS NULL AND from_message_id IS NOT NULL)
    AND NOT EXISTS (SELECT 1 FROM events WHERE deleted_at IS NULL AND events.starts_at = invitations.starts_at
                     AND lower(trim(events.title)) = lower(trim(invitations.title)))
    AND (SELECT mailbox FROM messages WHERE id = invitations.message_id) != 'trash'`

// stillOffered is an SQL condition on an invitation called invitations: it is the newest
// email about its event, which isn't cancelled or declined.
const stillOffered = `
    invitations.method != 'CANCEL' AND invitations.answer IS NOT 'declined'
    AND NOT EXISTS (SELECT 1 FROM invitations AS newer WHERE newer.uid = invitations.uid
                     AND (newer.sequence > invitations.sequence OR (newer.sequence = invitations.sequence AND newer.id > invitations.id)))`

// Answers to an invitation, as kept in invitations.answer.
const (
	acceptedAnswer  = "accepted"
	tentativeAnswer = "tentative"
	declinedAnswer  = "declined"
)

type invitationFromEmail struct {
	uid, title, location            string
	startsAt, endsAt                int64
	isAllDay                        bool
	method                          string
	sequence                        int
	organizerAddress, organizerName string
	myAddress                       string
	asksForReply                    bool
	answer                          *string
}

func saveInvitations(runner sqlRunner, messageID string, parsed *mailmessage.Message) error {
	myAddresses, err := queryStrings(runner, "SELECT lower(email_address) FROM sender_addresses")
	if err != nil {
		return err
	}
	for _, part := range parsed.Parts {
		if !part.ContentType.Is("text", "calendar") {
			continue
		}
		calendar, found := parseCalendar(string(part.Contents))
		if !found {
			continue
		}
		for _, invitation := range invitationsIn(calendar, myAddresses) {
			if _, err := runner.Exec(`INSERT INTO invitations (id, message_id, uid, title, starts_at, ends_at, is_all_day, location,
                                         method, sequence, organizer_address, organizer_name, my_address, asks_for_reply, answer)
                 VALUES (?1, ?2, ?3, ?4, ?5, ?6, ?7, ?8, ?9, ?10, ?11, ?12, ?13, ?14, ?15)`,
				newUlid(), messageID, invitation.uid, invitation.title, invitation.startsAt, invitation.endsAt, invitation.isAllDay,
				invitation.location, invitation.method, invitation.sequence, invitation.organizerAddress, invitation.organizerName,
				invitation.myAddress, invitation.asksForReply, invitation.answer); err != nil {
				return err
			}
			if invitation.method == "REQUEST" {
				if err := bringEventUpToDate(runner, messageID, invitation); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// invitationsIn are the events a calendar email invites to, or cancels. Answers to the
// person's own invitations (REPLY) and other scheduling messages are left out.
func invitationsIn(calendar calendarComponent, myAddresses []string) []invitationFromEmail {
	method := strings.ToUpper(calendar.text("METHOD"))
	if method == "" {
		method = "PUBLISH"
	}
	if method != "REQUEST" && method != "PUBLISH" && method != "CANCEL" {
		return nil
	}
	var invitations []invitationFromEmail
	for _, component := range calendar.components {
		if _, isChangedRepeat := component.property("RECURRENCE-ID"); component.name != "VEVENT" || isChangedRepeat {
			continue
		}
		events := eventsIn(calendarComponent{components: []calendarComponent{component}}, time.Local)
		if len(events) == 0 || events[0].uid == "" {
			continue
		}
		event := events[0]
		invitation := invitationFromEmail{
			uid: event.uid, title: event.title, location: event.location,
			startsAt: event.startsAt, endsAt: event.endsAt, isAllDay: event.isAllDay,
			method: method,
		}
		invitation.sequence, _ = strconv.Atoi(strings.TrimSpace(component.text("SEQUENCE")))
		if organizer, found := component.property("ORGANIZER"); found {
			invitation.organizerAddress = mailtoAddress(organizer.value)
			invitation.organizerName = commonName(organizer)
		}
		for _, attendee := range component.properties {
			address := mailtoAddress(attendee.value)
			if attendee.name != "ATTENDEE" || address == "" || !slices.Contains(myAddresses, strings.ToLower(address)) {
				continue
			}
			invitation.myAddress = address
			rsvp, _ := attendee.parameter("RSVP")
			invitation.asksForReply = strings.EqualFold(rsvp, "TRUE")
			status, _ := attendee.parameter("PARTSTAT")
			if answer := strings.ToLower(status); answer == acceptedAnswer || answer == tentativeAnswer || answer == declinedAnswer {
				invitation.answer = &answer
			}
			break
		}
		invitations = append(invitations, invitation)
	}
	return invitations
}

// bringEventUpToDate: an event put in the calendar from an earlier email about the same meeting
// takes the new time, title and place when this email is a newer version of the invitation.
func bringEventUpToDate(runner sqlRunner, messageID string, invitation invitationFromEmail) error {
	_, err := runner.Exec(`UPDATE events SET title = ?3, starts_at = ?4, ends_at = ?5, is_all_day = ?6, location = ?7,
                         needs_upload = needs_upload OR (SELECT calendar_account_id IS NOT NULL FROM calendars WHERE id = events.calendar_id),
                         updated_at = unixepoch()
         WHERE uid = ?1 AND deleted_at IS NULL AND from_message_id IS NOT NULL
           AND ?8 > (SELECT max(sequence) FROM invitations WHERE uid = ?1 AND message_id != ?2)`,
		invitation.uid, messageID, invitation.title, invitation.startsAt, invitation.endsAt, invitation.isAllDay,
		invitation.location, invitation.sequence)
	return err
}

// mailtoAddress is the address in "mailto:anna@example.com", or "" for anything else.
func mailtoAddress(value string) string {
	value = strings.TrimSpace(value)
	if len(value) < len("mailto:") || !strings.EqualFold(value[:len("mailto:")], "mailto:") {
		return ""
	}
	return strings.TrimSpace(value[len("mailto:"):])
}

func commonName(property calendarProperty) string {
	name, _ := property.parameter("CN")
	return strings.Trim(name, `"`)
}

type eventFromInvitation struct {
	messageID, uid, title, location string
	startsAt, endsAt                int64
	isAllDay                        bool
}

// addInvitationToCalendar puts the invited event in the calendar new events go to. Returns the event's id.
func addInvitationToCalendar(runner sqlRunner, invitationID string) (string, error) {
	var invitation eventFromInvitation
	found, err := queryOptional(runner, "SELECT message_id, uid, title, starts_at, ends_at, is_all_day, location FROM invitations WHERE id = ?1",
		[]any{invitationID}, &invitation.messageID, &invitation.uid, &invitation.title, &invitation.startsAt, &invitation.endsAt,
		&invitation.isAllDay, &invitation.location)
	if err != nil {
		return "", err
	}
	if !found {
		return "", errors.New("This invitation is gone.")
	}
	return insertEventFromInvitation(runner, invitation)
}

// ignoreInvitation: the meeting is no longer offered, in Calendar or on Today.
func ignoreInvitation(runner sqlRunner, invitationID string) error {
	_, err := runner.Exec("DELETE FROM invitations WHERE id = ?1", invitationID)
	return err
}

// answerInvitation keeps the person's answer and changes the calendar to match: accepted and
// tentative meetings are in it, declined ones are taken out. When the invitation asks for an
// answer, it goes to the organizer by email right away. Returns what to confirm to the person.
func answerInvitation(runner sqlRunner, invitationID string, answer string, now time.Time) (string, error) {
	confirmations := map[string]string{acceptedAnswer: "Accepted", tentativeAnswer: "Answered maybe", declinedAnswer: "Declined"}
	confirmation, isKnown := confirmations[answer]
	if !isKnown {
		return "", errors.New("An invitation is answered with accepted, tentative or declined.")
	}
	var invitation invitationFromEmail
	var messageID string
	found, err := queryOptional(runner, `SELECT message_id, uid, title, starts_at, ends_at, is_all_day, location, sequence,
                organizer_address, organizer_name, my_address, asks_for_reply
         FROM invitations WHERE id = ?1`, []any{invitationID},
		&messageID, &invitation.uid, &invitation.title, &invitation.startsAt, &invitation.endsAt, &invitation.isAllDay,
		&invitation.location, &invitation.sequence, &invitation.organizerAddress, &invitation.organizerName,
		&invitation.myAddress, &invitation.asksForReply)
	if err != nil {
		return "", err
	}
	if !found {
		return "", errors.New("This invitation is gone.")
	}
	if invitation.myAddress == "" {
		return "", errors.New("This invitation isn't addressed to you.")
	}
	if _, err := runner.Exec("UPDATE invitations SET answer = ?2 WHERE id = ?1", invitationID, answer); err != nil {
		return "", err
	}
	if answer == declinedAnswer {
		_, err = runner.Exec(`UPDATE events SET deleted_at = unixepoch(), needs_upload = (remote_address IS NOT NULL OR needs_upload)
             WHERE deleted_at IS NULL AND from_message_id IS NOT NULL
               AND (uid = ?1 OR from_message_id IN (SELECT message_id FROM invitations WHERE uid = ?1))`, invitation.uid)
	} else {
		_, err = addInvitationToCalendar(runner, invitationID)
	}
	if err != nil {
		return "", err
	}
	if !invitation.asksForReply || invitation.organizerAddress == "" || strings.EqualFold(invitation.organizerAddress, invitation.myAddress) {
		return confirmation, nil
	}
	if err := sendInvitationReply(runner, messageID, invitation, answer, now); err != nil {
		return "", err
	}
	organizer := invitation.organizerName
	if organizer == "" {
		organizer = invitation.organizerAddress
	}
	return confirmation + ", reply sent to " + organizer, nil
}

// sendInvitationReply puts the answer in the outbox, from the address the invitation was sent to.
func sendInvitationReply(runner sqlRunner, messageID string, invitation invitationFromEmail, answer string, now time.Time) error {
	senderAddressID, err := senderAddressNamed(runner, invitation.myAddress)
	if err != nil {
		return err
	}
	if senderAddressID == "" {
		if senderAddressID, err = senderAddressTheOriginalWentTo(runner, messageID); err != nil {
			return err
		}
	}
	sender, err := readSenderAddress(runner, senderAddressID)
	if err != nil {
		return err
	}
	me := sender.DisplayName
	if me == "" {
		me = invitation.myAddress
	}
	subjects := map[string]string{acceptedAnswer: "Accepted", tentativeAnswer: "Tentative", declinedAnswer: "Declined"}
	bodies := map[string]string{acceptedAnswer: " accepted this invitation.", tentativeAnswer: " might attend.", declinedAnswer: " declined this invitation."}
	organizer := addressList([]mailmessage.Address{{Name: invitation.organizerName, Address: invitation.organizerAddress}})
	_, err = runner.Exec(`INSERT INTO drafts (id, sender_address_id, to_addresses, subject, body, calendar_reply, send_at, updated_at)
         VALUES (?1, ?2, ?3, ?4, ?5, ?6, ?7, ?7)`,
		newUlid(), senderAddressID, organizer, subjects[answer]+": "+invitation.title, me+bodies[answer],
		invitationReplyText(invitation, answer, sender.DisplayName, now), now.Unix())
	return err
}

func senderAddressNamed(runner sqlRunner, emailAddress string) (string, error) {
	var senderAddressID string
	_, err := queryOptional(runner, "SELECT id FROM sender_addresses WHERE lower(email_address) = lower(?1) ORDER BY id != account_id LIMIT 1",
		[]any{emailAddress}, &senderAddressID)
	return senderAddressID, err
}

// invitationReplyText is the iCalendar REPLY: the meeting, and only the person's own attendee line.
func invitationReplyText(invitation invitationFromEmail, answer string, myName string, now time.Time) string {
	event := calendarComponent{name: "VEVENT", properties: []calendarProperty{
		plainProperty("UID", invitation.uid),
		plainProperty("SEQUENCE", strconv.Itoa(invitation.sequence)),
		plainProperty("DTSTAMP", utcText(now.Unix())),
	}}
	if invitation.isAllDay {
		event.properties = append(event.properties, dateProperty("DTSTART", invitation.startsAt), dateProperty("DTEND", invitation.endsAt))
	} else {
		event.properties = append(event.properties,
			plainProperty("DTSTART", utcText(invitation.startsAt)), plainProperty("DTEND", utcText(invitation.endsAt)))
	}
	attendee := personProperty("ATTENDEE", myName, invitation.myAddress)
	attendee.parameters = append([][2]string{{"PARTSTAT", strings.ToUpper(answer)}}, attendee.parameters...)
	event.properties = append(event.properties,
		textProperty("SUMMARY", invitation.title),
		personProperty("ORGANIZER", invitation.organizerName, invitation.organizerAddress),
		attendee)
	return writeCalendar(calendarComponent{
		name: "VCALENDAR",
		properties: []calendarProperty{
			plainProperty("VERSION", "2.0"),
			plainProperty("PRODID", "-//Scritto//Scritto//EN"),
			plainProperty("METHOD", "REPLY"),
		},
		components: []calendarComponent{event},
	})
}

// personProperty is an ORGANIZER or ATTENDEE line, with the name in quotes when it needs them.
func personProperty(name string, personName string, address string) calendarProperty {
	property := plainProperty(name, "mailto:"+address)
	if personName = strings.ReplaceAll(personName, `"`, ""); personName != "" {
		if strings.ContainsAny(personName, ",;:") {
			personName = `"` + personName + `"`
		}
		property.parameters = [][2]string{{"CN", personName}}
	}
	return property
}

// readOlderInvitationsAgain reads again the invitations saved before Scritto kept their organizer
// and attendees, so their emails can be answered too.
func (scritto *Scritto) readOlderInvitationsAgain() error {
	messageIDs, err := queryStrings(scritto.screens, "SELECT DISTINCT message_id FROM invitations WHERE needs_reading_again")
	if err != nil {
		return err
	}
	for _, messageID := range messageIDs {
		// A saved email that can't be read any more loses its invitation.
		parsed, _ := parseSavedMessage(scritto.screens, scritto.savedMessages.folder, messageID)
		err := inTransaction(scritto.changes, func(transaction *sql.Tx) error {
			if _, err := transaction.Exec("DELETE FROM invitations WHERE message_id = ?1", messageID); err != nil || parsed == nil {
				return err
			}
			return saveInvitations(transaction, messageID, parsed)
		})
		if err != nil {
			return err
		}
	}
	return nil
}
