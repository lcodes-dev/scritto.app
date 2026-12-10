package core

// System notifications for reminders (to-dos with a time) and event alerts.
// Each is shown once; one that is a day late (an event: an hour after it
// started) is not shown any more.

import (
	"database/sql"
	"fmt"
	"time"
)

// longestAlert: event alerts are looked for this far ahead.
const longestAlert = 7 * 86_400

type DueNotification struct {
	NotificationID string `json:"notificationId"`
	Title          string `json:"title"`
	Body           string `json:"body"`
	// Opens is what pressing it opens: "conversation:<id>", "todo:<id>" or "event:<id>".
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
                coalesce('conversation:' || messages.conversation_id, 'todo:' || todos.id)
         FROM todos LEFT JOIN messages ON messages.id = todos.from_message_id
         WHERE todos.remind_at > ?1 AND todos.done_at IS NULL AND todos.deleted_at IS NULL`, nowSeconds-86_400)
	if err != nil {
		return nil, err
	}
	occurrences, err := readOccurrences(runner, nowSeconds-3_600, nowSeconds+longestAlert, now)
	if err != nil {
		return nil, err
	}
	for _, occurrence := range occurrences {
		if occurrence.alertMinutesBefore == nil || occurrence.isAllDay {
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
