package core

// Calendar invitations that come by email (a text/calendar part). Today shows
// them under Coming up with + Add until a calendar has the event.

import (
	"errors"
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

func saveInvitations(runner sqlRunner, messageID string, parsed *mailmessage.Message) error {
	for _, part := range parsed.Parts {
		if !part.ContentType.Is("text", "calendar") {
			continue
		}
		calendar, found := parseCalendar(string(part.Contents))
		if !found {
			continue
		}
		for _, event := range eventsIn(calendar, time.Local) {
			if event.uid == "" || event.isChangedRepeat {
				continue
			}
			if _, err := runner.Exec(`INSERT INTO invitations (id, message_id, uid, title, starts_at, ends_at, is_all_day, location)
                 VALUES (?1, ?2, ?3, ?4, ?5, ?6, ?7, ?8)`,
				newUlid(), messageID, event.uid, event.title, event.startsAt, event.endsAt, event.isAllDay, event.location); err != nil {
				return err
			}
		}
	}
	return nil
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
