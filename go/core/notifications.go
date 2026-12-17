package core

// System notifications for new mail of the inbox's own list, reminders (to-dos with a time) and event alerts.
// Each is shown once; one that is a day late (an event: an hour after it
// started) is not shown any more.

import (
	"database/sql"
	"fmt"
	"slices"
	"time"
)

// longestAlert: event alerts are looked for this far ahead.
const longestAlert = 7 * 86_400

type DueNotification struct {
	NotificationID string `json:"notificationId"`
	Title          string `json:"title"`
	Body           string `json:"body"`
	// Opens is what pressing it opens: "conversation:<id>", "newsender:<address>", "todo:<id>" or "event:<id>".
	Opens string `json:"opens"`
}

type notificationCandidate struct {
	notificationID string
	dueAt          int64
	notification   DueNotification
}

// takeDueNotifications are the notifications to show now; they count as shown from here on.
func takeDueNotifications(runner sqlRunner, now time.Time) ([]DueNotification, error) {
	candidates, err := notificationCandidates(runner, now)
	if err != nil {
		return nil, err
	}
	due := []DueNotification{}
	for _, candidate := range candidates {
		if candidate.dueAt > now.Unix() {
			continue
		}
		result, err := runner.Exec("INSERT OR IGNORE INTO shown_notifications (notification_id, shown_at) VALUES (?1, ?2)",
			candidate.notificationID, now.Unix())
		if err != nil {
			return nil, err
		}
		if inserted, _ := result.RowsAffected(); inserted == 1 {
			due = append(due, candidate.notification)
		}
	}
	return due, nil
}

// nextNotificationAt is when the next notification is due, to wake up for it.
func nextNotificationAt(runner sqlRunner, now time.Time) (*int64, error) {
	candidates, err := notificationCandidates(runner, now)
	if err != nil {
		return nil, err
	}
	var next *int64
	for _, candidate := range candidates {
		if candidate.dueAt > now.Unix() && (next == nil || candidate.dueAt < *next) {
			dueAt := candidate.dueAt
			next = &dueAt
		}
	}
	return next, nil
}

// backFromLaterToNotify: mail set for Later, when it comes back.
func backFromLaterToNotify(runner sqlRunner, now time.Time) ([]notificationCandidate, error) {
	return queryAll(runner, func(rows *sql.Rows) (notificationCandidate, error) {
		var candidate notificationCandidate
		var conversationID, senderName, subject string
		if err := rows.Scan(&conversationID, &senderName, &subject, &candidate.dueAt); err != nil {
			return candidate, err
		}
		candidate.notificationID = fmt.Sprintf("later:%s:%d", conversationID, candidate.dueAt)
		candidate.notification = DueNotification{NotificationID: "later:" + conversationID, Title: senderName,
			Body: "Back from Later · " + shownSubject(subject), Opens: "conversation:" + conversationID}
		return candidate, nil
	}, `SELECT conversations.id, coalesce(nullif(newest.sender_name, ''), newest.sender_address), newest.subject, conversations.later_until
         FROM conversations JOIN messages AS newest ON newest.id = conversations.newest_message_id
         WHERE conversations.later_until > ?1 AND conversations.is_in_inbox = 1
           AND conversations.account_id NOT IN (`+quietAccounts+`)`, now.Unix()-86_400)
}

// followUpsToNotify: a sent email nobody replied to, on the day its follow-up comes due.
func followUpsToNotify(runner sqlRunner, now time.Time) ([]notificationCandidate, error) {
	return queryAll(runner, func(rows *sql.Rows) (notificationCandidate, error) {
		var candidate notificationCandidate
		var messageID, conversationID, recipients, subject string
		if err := rows.Scan(&messageID, &conversationID, &recipients, &subject, &candidate.dueAt); err != nil {
			return candidate, err
		}
		candidate.notificationID = fmt.Sprintf("followup:%s:%d", messageID, candidate.dueAt)
		candidate.notification = DueNotification{NotificationID: "followup:" + messageID, Title: "No reply yet from " + recipients,
			Body: shownSubject(subject), Opens: "conversation:" + conversationID}
		return candidate, nil
	}, `SELECT sent.id, sent.conversation_id, sent.recipients, sent.subject, follow_ups.due_at
         FROM follow_ups JOIN messages AS sent ON sent.id = follow_ups.message_id
         WHERE follow_ups.due_at > ?1 AND sent.account_id NOT IN (`+quietAccounts+`)
           AND NOT EXISTS (SELECT 1 FROM messages AS reply WHERE reply.conversation_id = sent.conversation_id
                AND reply.received_at > sent.received_at
                AND reply.sender_address NOT IN (SELECT lower(email_address) FROM sender_addresses))`, now.Unix()-86_400)
}

// newestMailToNotify: only mail from the last few minutes, so opening Scritto after a while doesn't bring a pile.
const newestMailToNotify = 10 * 60

// newMailToNotify are unread emails that just came to the inbox's own list: not bundled, not spam,
// not from a blocked sender, and not from a new sender waiting to be let in.
func newMailToNotify(runner sqlRunner, now time.Time) ([]notificationCandidate, error) {
	holdsNewSenders, err := isSettingOn(runner, "hold_new_senders")
	if err != nil {
		return nil, err
	}
	return queryAll(runner, func(rows *sql.Rows) (notificationCandidate, error) {
		var candidate notificationCandidate
		var messageID, conversationID, senderName, subject, preview, senderAddress string
		var isNewSender bool
		if err := rows.Scan(&messageID, &conversationID, &senderName, &subject, &preview, &candidate.dueAt, &isNewSender, &senderAddress); err != nil {
			return candidate, err
		}
		candidate.notificationID = "mail:" + messageID
		body := subject
		if isNewSender {
			body = "New sender, waiting to be let in · " + subject
		}
		if preview != "" {
			body += "\n" + preview
		}
		candidate.notification = DueNotification{NotificationID: "mail:" + messageID, Title: senderName, Body: body,
			Opens: "inbox:" + conversationID}
		if isNewSender {
			candidate.notification.Opens = "newsender:" + senderAddress
		}
		return candidate, nil
	}, fmt.Sprintf(`SELECT messages.id, conversations.id, coalesce(nullif(messages.sender_name, ''), messages.sender_address),
                messages.subject, messages.preview, messages.received_at,
                ?3 AND %[2]s AS is_new_sender, lower(messages.sender_address)
         FROM messages JOIN conversations ON conversations.id = messages.conversation_id
         WHERE messages.received_at > ?1 AND NOT messages.is_read AND messages.mailbox = 'inbox'
           AND conversations.is_in_inbox = 1 AND (conversations.bundle IS NULL OR (?3 AND %[2]s)) AND conversations.shown_at <= ?2
           AND NOT conversations.is_from_blocked_sender AND %[1]s AND conversations.account_id NOT IN (%[3]s)
           AND lower(messages.sender_address) NOT IN (SELECT lower(email_address) FROM sender_addresses)`,
		notInAnArchivedAccount, "("+fromANewSender(now)+")", quietAccounts), now.Unix()-newestMailToNotify, now.Unix(), holdsNewSenders)
}

func notificationCandidates(runner sqlRunner, now time.Time) ([]notificationCandidate, error) {
	nowSeconds := now.Unix()
	candidates, err := queryAll(runner, func(rows *sql.Rows) (notificationCandidate, error) {
		var todoID string
		var candidate notificationCandidate
		if err := rows.Scan(&todoID, &candidate.notification.Title, &candidate.dueAt, &candidate.notification.Opens); err != nil {
			return candidate, err
		}
		candidate.notificationID = fmt.Sprintf("todo:%s:%d", todoID, candidate.dueAt)
		candidate.notification.NotificationID = "todo:" + todoID
		candidate.notification.Body = "Reminder"
		return candidate, nil
	}, `SELECT todos.id, todos.title, todos.remind_at,
                'todo:' || todos.id
         FROM todos LEFT JOIN messages ON messages.id = todos.from_message_id
         WHERE todos.remind_at > ?1 AND todos.done_at IS NULL AND todos.deleted_at IS NULL
           AND (messages.account_id IS NULL OR messages.account_id NOT IN (`+quietAccounts+`))`, nowSeconds-86_400)
	if err != nil {
		return nil, err
	}
	// A to-do due on a day, without a time, is called at 9:00 that day.
	today := dateOf(now)
	nineToday := time.Date(today.Year, today.Month, today.Day, 9, 0, 0, 0, now.Location()).Unix()
	dueToday, err := queryAll(runner, func(rows *sql.Rows) (notificationCandidate, error) {
		var todoID string
		candidate := notificationCandidate{dueAt: nineToday}
		if err := rows.Scan(&todoID, &candidate.notification.Title, &candidate.notification.Opens); err != nil {
			return candidate, err
		}
		candidate.notificationID = fmt.Sprintf("todo:%s:%s", todoID, today.String())
		candidate.notification.NotificationID = "todo:" + todoID
		candidate.notification.Body = "To-do for today"
		return candidate, nil
	}, `SELECT todos.id, todos.title, 'todo:' || todos.id
         FROM todos LEFT JOIN messages ON messages.id = todos.from_message_id
         WHERE todos.due_on = ?1 AND todos.remind_at IS NULL AND todos.done_at IS NULL AND todos.deleted_at IS NULL
           AND (messages.account_id IS NULL OR messages.account_id NOT IN (`+quietAccounts+`))`, today.String())
	if err != nil {
		return nil, err
	}
	candidates = append(candidates, dueToday...)
	for _, read := range []func(sqlRunner, time.Time) ([]notificationCandidate, error){newMailToNotify, backFromLaterToNotify, followUpsToNotify} {
		more, err := read(runner, now)
		if err != nil {
			return nil, err
		}
		candidates = append(candidates, more...)
	}
	occurrences, err := readOccurrences(runner, nowSeconds-3_600, nowSeconds+longestAlert, now)
	if err != nil {
		return nil, err
	}
	// An event is quiet when it came of a quiet account's email, or is in that account's own calendar.
	quietEvents, err := queryStrings(runner, `SELECT events.id FROM events
         LEFT JOIN messages ON messages.id = events.from_message_id
         JOIN calendars ON calendars.id = events.calendar_id
         LEFT JOIN calendar_accounts ON calendar_accounts.id = calendars.calendar_account_id
         WHERE messages.account_id IN (`+quietAccounts+`)
            OR lower(calendar_accounts.user_name) IN (SELECT lower(email_address) FROM accounts WHERE notifications_off)`)
	if err != nil {
		return nil, err
	}
	for _, occurrence := range occurrences {
		if occurrence.alertMinutesBefore == nil || occurrence.isAllDay || slices.Contains(quietEvents, occurrence.eventID) {
			continue
		}
		starts := localTime(occurrence.startsAt, now).Format("15:04")
		body := "Starts at " + starts
		if occurrence.location != "" {
			body += ", " + occurrence.location
		}
		candidates = append(candidates, notificationCandidate{
			notificationID: fmt.Sprintf("event:%s:%d", occurrence.eventID, occurrence.startsAt),
			dueAt:          occurrence.startsAt - *occurrence.alertMinutesBefore*60,
			notification: DueNotification{
				NotificationID: "event:" + occurrence.eventID,
				Title:          occurrence.title,
				Body:           body,
				Opens:          "event:" + occurrence.eventID,
			},
		})
	}
	return candidates, nil
}
