package core

// What is tied to an email: the to-dos, events and notes made from it and
// the imported issues linked to it, for the Linked panels of a conversation
// and a note.

import (
	"database/sql"
	"fmt"
	"strings"
	"time"
)

type LinkedItem struct {
	// Kind is "issue", "todo", "event" or "note".
	Kind  string `json:"kind"`
	ID    string `json:"id"`
	Title string `json:"title"`
	// Detail is "GitHub kiko-shop#230", "Today · Reminder 11:30", "Done 11:12", "Thu 3 Dec · 15:00", or a line of the note.
	Detail string `json:"detail"`
	IsDone bool   `json:"isDone"`
	// IsDue: a reminder whose time has come.
	IsDue bool `json:"isDue"`
}

const fromThisConversation = "IN (SELECT id FROM messages WHERE conversation_id = ?1)"

// readLinkedToConversation are the issues linked to any email of the conversation, and the to-dos (open
// first), events and notes made from one.
func readLinkedToConversation(runner sqlRunner, conversationID string, now time.Time) ([]LinkedItem, error) {
	linked, err := readLinkedIssues(runner, "todos.from_message_id "+fromThisConversation, conversationID)
	if err != nil {
		return nil, err
	}
	todos, err := readLinkedTodos(runner,
		"todos.note_id IS NULL AND todos.connection_id IS NULL AND todos.from_message_id "+fromThisConversation,
		conversationID, now)
	if err != nil {
		return nil, err
	}
	events, err := readLinkedEvents(runner, "events.from_message_id "+fromThisConversation, conversationID, now)
	if err != nil {
		return nil, err
	}
	notes, err := readLinkedNotes(runner, "notes.message_id "+fromThisConversation, conversationID)
	if err != nil {
		return nil, err
	}
	linked = append(linked, todos...)
	linked = append(linked, events...)
	return append(linked, notes...), nil
}

// readIssuesToLink are the open imported issues that could be linked to the conversation: those not linked to it yet.
func readIssuesToLink(runner sqlRunner, conversationID string) ([]LinkedItem, error) {
	return readLinkedIssues(runner,
		"todos.done_at IS NULL AND (todos.from_message_id IS NULL OR todos.from_message_id NOT "+fromThisConversation+")",
		conversationID)
}

func readEventsOfTheNotesEmail(runner sqlRunner, noteID string, now time.Time) ([]LinkedItem, error) {
	return readLinkedEvents(runner, `(events.from_message_id = (SELECT message_id FROM notes WHERE id = ?1)
          OR events.id = (SELECT event_id FROM notes WHERE id = ?1))`, noteID, now)
}

func readLinkedTodos(runner sqlRunner, condition string, id string, now time.Time) ([]LinkedItem, error) {
	today := dateOf(now)
	return queryAll(runner, func(rows *sql.Rows) (LinkedItem, error) {
		item := LinkedItem{Kind: "todo"}
		var dueOn sql.NullString
		var remindAt, doneAt sql.NullInt64
		if err := rows.Scan(&item.ID, &item.Title, &dueOn, &remindAt, &doneAt); err != nil {
			return item, err
		}
		if doneAt.Valid {
			item.Detail = "Done " + shortTimeLabel(doneAt.Int64, now)
		} else {
			var parts []string
			day := parseOptionalDate(dueOn)
			if day == nil && remindAt.Valid {
				reminderDay := dateOf(localTime(remindAt.Int64, now))
				day = &reminderDay
			}
			if day != nil {
				parts = append(parts, dayLabel(*day, today))
			}
			if remindAt.Valid {
				parts = append(parts, "Reminder "+localTime(remindAt.Int64, now).Format("15:04"))
			}
			item.Detail = strings.Join(parts, " · ")
		}
		item.IsDone = doneAt.Valid
		item.IsDue = !doneAt.Valid && remindAt.Valid && remindAt.Int64 <= now.Unix()
		return item, nil
	}, fmt.Sprintf(`SELECT todos.id, todos.title, todos.due_on, todos.remind_at, todos.done_at
         FROM todos WHERE todos.deleted_at IS NULL AND %s
         ORDER BY todos.done_at IS NOT NULL, todos.created_at`, condition), id)
}

// readLinkedIssues are imported to-dos: issues from GitHub, Jira and Linear, and tasks from Todoist.
func readLinkedIssues(runner sqlRunner, condition string, id string) ([]LinkedItem, error) {
	return queryAll(runner, func(rows *sql.Rows) (LinkedItem, error) {
		item := LinkedItem{Kind: "issue"}
		var serviceID, label string
		if err := rows.Scan(&item.ID, &item.Title, &serviceID, &label, &item.IsDone); err != nil {
			return item, err
		}
		serviceName := serviceID
		if service, err := serviceWithID(serviceID); err == nil {
			serviceName = service.Name
		}
		item.Detail = serviceName + " " + label
		if label == serviceName {
			item.Detail = label
		}
		return item, nil
	}, fmt.Sprintf(`SELECT todos.id, todos.title, connections.service, coalesce(todos.imported_label, ''), todos.done_at IS NOT NULL
         FROM todos JOIN connections ON connections.id = todos.connection_id
         WHERE todos.deleted_at IS NULL AND %s
         ORDER BY todos.done_at IS NOT NULL, connections.service, todos.created_at`, condition), id)
}

func readLinkedEvents(runner sqlRunner, condition string, id string, now time.Time) ([]LinkedItem, error) {
	today := dateOf(now)
	return queryAll(runner, func(rows *sql.Rows) (LinkedItem, error) {
		item := LinkedItem{Kind: "event"}
		var startsAt int64
		var isAllDay bool
		if err := rows.Scan(&item.ID, &item.Title, &startsAt, &isAllDay); err != nil {
			return item, err
		}
		if isAllDay {
			item.Detail = dayLabel(allDayDate(startsAt), today) + " · All day"
		} else {
			moment := localTime(startsAt, now)
			item.Detail = dayLabel(dateOf(moment), today) + " · " + moment.Format("15:04")
		}
		return item, nil
	}, fmt.Sprintf(`SELECT events.id, events.title, events.starts_at, events.is_all_day
         FROM events WHERE events.deleted_at IS NULL AND %s
         ORDER BY events.starts_at`, condition), id)
}

func readLinkedNotes(runner sqlRunner, condition string, id string) ([]LinkedItem, error) {
	return queryAll(runner, func(rows *sql.Rows) (LinkedItem, error) {
		item := LinkedItem{Kind: "note"}
		var text string
		err := rows.Scan(&item.ID, &item.Title, &text)
		item.Detail = firstLineAfterTheTitle(text, item.Title)
		return item, err
	}, fmt.Sprintf(`SELECT notes.id, notes.title, notes.text FROM notes
         WHERE notes.deleted_at IS NULL AND %s
         ORDER BY notes.created_at`, condition), id)
}

func firstLineAfterTheTitle(text string, title string) string {
	for _, line := range textLines(text) {
		line = strings.TrimSpace(line)
		if line != "" && line != title {
			runes := []rune(line)
			return string(runes[:min(len(runes), 140)])
		}
	}
	return ""
}
