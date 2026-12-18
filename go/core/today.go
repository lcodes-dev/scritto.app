package core

import (
	"cmp"
	"database/sql"
	"fmt"
	"slices"
	"strings"
	"time"
)

type TodayScreen struct {
	// Greeting is "Good morning, Lorenzo".
	Greeting  string `json:"greeting"`
	DateTitle string `json:"dateTitle"`
	Summary   string `json:"summary"`
	// NotSent are emails that couldn't be sent, shown first.
	NotSent []NotSentEmail `json:"notSent"`
	// SignedOut are connections that need signing in again (or a new token), shown after NotSent.
	SignedOut []SignedOutConnection `json:"signedOut"`
	NeedsYou  []TodaySection        `json:"needsYou"`
	// NoReplyYet are sent emails nobody replied to in the days the person chose.
	NoReplyYet []NoReplyYet `json:"noReplyYet"`
	// NewSenders are senders to allow or block, shown after the other sections.
	NewSenders []NewSender `json:"newSenders"`
	// TodosAndReminders are to-dos due today or before, and today's reminders.
	TodosAndReminders []PlanRow       `json:"todosAndReminders"`
	ComingUp          []ComingUpEvent `json:"comingUp"`
	// ComingDays are the to-dos and reminders of the coming week, day by day after today.
	ComingDays []ComingDay `json:"comingDays"`
	// WithoutADate are the open to-dos with no day and no time.
	WithoutADate []PlanRow `json:"withoutADate"`
	// Bundles are newsletters and notifications, kept out of the sections above.
	Bundles []BundleCard `json:"bundles"`
	// Tomorrow is where "Tomorrow" moves a to-do: 2026-12-04.
	Tomorrow string `json:"tomorrow"`
	// InAnHour is where "In 1 hour" moves a reminder.
	InAnHour      int64  `json:"inAnHour"`
	InAnHourLabel string `json:"inAnHourLabel"`
}

type ComingDay struct {
	// Heading is "Tomorrow" or "Monday 14 December".
	Heading string    `json:"heading"`
	Plans   []PlanRow `json:"plans"`
}

type PlanRow struct {
	// ID is the to-do's id.
	ID    string `json:"id"`
	Title string `json:"title"`
	// IsReminder: a to-do with a time.
	IsReminder bool `json:"isReminder"`
	// Detail is "To-do · from Anna Ferri" or "Reminder".
	Detail string `json:"detail"`
	// TimeLabel is "Overdue", the reminder's time, or nothing.
	TimeLabel      string  `json:"timeLabel"`
	IsOverdue      bool    `json:"isOverdue"`
	ConversationID *string `json:"conversationId"`
	// Source is the service an imported to-do came from, as "github"; empty for Scritto's own.
	Source string `json:"source"`
}

// planSourceColumns and planSourceJoin read where a to-do came from, for planDetail.
const planSourceColumns = "coalesce(connections.service, ''), coalesce(todos.imported_kind, ''), coalesce(todos.imported_label, '')"
const planSourceJoin = "LEFT JOIN connections ON connections.id = todos.connection_id"

// planDetail is "To-do · from Anna Ferri", "Reminder", or "GitHub issue · kiko-shop#231" for an imported one.
func planDetail(row *PlanRow, kind string, senderName sql.NullString, service string, importedKind string, importedLabel string) {
	row.Source = service
	if service != "" {
		row.Detail = importedDescription(service, importedKind, importedLabel)
		return
	}
	row.Detail = kind
	if senderName.Valid {
		row.Detail += " · from " + senderName.String
	}
}

type SignedOutConnection struct {
	ConnectionID string `json:"connectionId"`
	Service      string `json:"service"`
	// Name is "GitHub".
	Name    string `json:"name"`
	Problem string `json:"problem"`
}

type NotSentEmail struct {
	DraftID     string `json:"draftId"`
	Subject     string `json:"subject"`
	SendProblem string `json:"sendProblem"`
}

type NoReplyYet struct {
	MessageID      string `json:"messageId"`
	ConversationID string `json:"conversationId"`
	// Recipients is who it was sent to.
	Recipients string `json:"recipients"`
	Subject    string `json:"subject"`
	// TimeLabel is when it was sent.
	TimeLabel string `json:"timeLabel"`
}

type TodaySection struct {
	Title string     `json:"title"`
	Rows  []TodayRow `json:"rows"`
}

type TodayRow struct {
	ConversationID string `json:"conversationId"`
	Title          string `json:"title"`
	Detail         string `json:"detail"`
	TimeLabel      string `json:"timeLabel"`
	// SenderLogo is the brand logo of a verified sender.
	SenderLogo *string `json:"senderLogo"`
}

const MostRowsPerSection = 20

func readTodayScreen(runner sqlRunner, now time.Time) (TodayScreen, error) {
	var today TodayScreen
	newSenders, err := readNewSenders(runner, now)
	if err != nil {
		return today, err
	}
	isFromANewSender := func(row TodayRow) bool {
		for _, sender := range newSenders {
			if sender.ConversationID == row.ConversationID {
				return true
			}
		}
		return false
	}

	oneWeekAgo := now.AddDate(0, 0, -7).Unix()
	// Unread mail of the inbox's own list, bundles left out. Mail set for Later or to follow up comes back
	// in its own sections when it's due.
	toRead, err := readTodayRows(runner, "conversations.unread_count > 0 AND conversations.shown_at >= ?2 AND conversations.bundle IS NULL",
		"newest.subject", 0, now)
	if err != nil {
		return today, err
	}
	toRead = keepRows(toRead, func(row TodayRow) bool { return !isFromANewSender(row) })

	// They answered something I wrote and I read it, or I finished a to-do made
	// from their email; either way I haven't written back since.
	toReply, err := readTodayRows(runner,
		fmt.Sprintf(`conversations.bundle IS NULL AND conversations.shown_at >= ?2
             AND lower(newest.sender_address) NOT IN (SELECT lower(email_address) FROM sender_addresses)
             AND ((conversations.unread_count = 0 AND EXISTS (
                     SELECT 1 FROM messages AS mine WHERE mine.conversation_id = conversations.id
                     AND lower(mine.sender_address) IN (SELECT lower(email_address) FROM sender_addresses)))
                  OR %s IS NOT NULL)`, finishedTodo),
		fmt.Sprintf("coalesce(%s, newest.subject)", finishedTodo), oneWeekAgo, now)
	if err != nil {
		return today, err
	}
	toRead = keepRows(toRead, func(row TodayRow) bool {
		for _, reply := range toReply {
			if reply.ConversationID == row.ConversationID {
				return false
			}
		}
		return true
	})

	twoDaysAgo := now.AddDate(0, 0, -2).Unix()
	backFromLater, err := readTodayRows(runner, "conversations.later_until >= ?2 AND conversations.shown_at >= ?2", "newest.subject", twoDaysAgo, now)
	if err != nil {
		return today, err
	}

	toRead = keepRows(toRead, func(row TodayRow) bool {
		for _, back := range backFromLater {
			if back.ConversationID == row.ConversationID {
				return false
			}
		}
		return true
	})
	today.NeedsYou = []TodaySection{}
	for _, section := range []TodaySection{{"To reply", toReply}, {"To read", toRead}, {"Back from Later", backFromLater}} {
		if len(section.Rows) > 0 {
			today.NeedsYou = append(today.NeedsYou, section)
		}
	}

	inAnHour := now.Add(time.Hour)
	if today.Greeting, err = greeting(runner, now); err != nil {
		return today, err
	}
	today.DateTitle = longDateLabel(now)
	if today.NotSent, err = readNotSentEmails(runner); err != nil {
		return today, err
	}
	if today.SignedOut, err = readSignedOutConnections(runner); err != nil {
		return today, err
	}
	if today.NoReplyYet, err = readNoReplyYet(runner, now.Unix(), now); err != nil {
		return today, err
	}
	today.NewSenders = newSenders
	if today.TodosAndReminders, err = readTodosAndReminders(runner, now); err != nil {
		return today, err
	}
	if today.WithoutADate, err = readTodosWithoutADate(runner); err != nil {
		return today, err
	}
	if today.ComingDays, err = readComingDays(runner, now); err != nil {
		return today, err
	}
	if today.ComingUp, err = readComingUp(runner, now, 8); err != nil {
		return today, err
	}
	if today.Bundles, err = readBundleCards(runner, now, nil, false); err != nil {
		return today, err
	}
	today.Tomorrow = dateOf(now).addDays(1).String()
	today.InAnHour = inAnHour.Unix()
	today.InAnHourLabel = laterLabel(inAnHour, now)
	switch count := today.thingsNeedingYou(); count {
	case 0:
		today.Summary = "Nothing needs you right now"
	case 1:
		today.Summary = "1 thing needs you"
	default:
		today.Summary = fmt.Sprintf("%d things need you", count)
	}
	return today, nil
}

func keepRows[Row any](rows []Row, keep func(Row) bool) []Row {
	kept := []Row{}
	for _, row := range rows {
		if keep(row) {
			kept = append(kept, row)
		}
	}
	return kept
}

func (today TodayScreen) thingsNeedingYou() int {
	count := len(today.NotSent) + len(today.SignedOut) + len(today.NoReplyYet) + len(today.NewSenders) + len(today.TodosAndReminders)
	for _, section := range today.NeedsYou {
		count += len(section.Rows)
	}
	return count
}

// readTodosAndReminders are open to-dos due today or before, and those with a time before the end of today (reminders).
// importedOverdueDays: an imported item overdue longer than this stays in To-do, out of Up next;
// tasks forgotten in another app for years shouldn't fill it.
const importedOverdueDays = 7

func readTodosAndReminders(runner sqlRunner, now time.Time) ([]PlanRow, error) {
	today := dateOf(now)
	tomorrow := today.addDays(1)
	endOfToday := time.Date(tomorrow.Year, tomorrow.Month, tomorrow.Day, 0, 0, 0, 0, now.Location())
	return queryAll(runner, func(rows *sql.Rows) (PlanRow, error) {
		var row PlanRow
		var dueOn, senderName sql.NullString
		var remindAt sql.NullInt64
		var service, importedKind, importedLabel string
		if err := rows.Scan(&row.ID, &row.Title, &dueOn, &remindAt, &senderName, &row.ConversationID, &service, &importedKind, &importedLabel); err != nil {
			return row, err
		}
		if remindAt.Valid {
			row.IsOverdue = dateOf(localTime(remindAt.Int64, now)).before(today)
		} else {
			row.IsOverdue = dueOn.Valid && dueOn.String < today.String()
		}
		kind := "To-do"
		if remindAt.Valid {
			kind = "Reminder"
		}
		row.IsReminder = remindAt.Valid
		planDetail(&row, kind, senderName, service, importedKind, importedLabel)
		switch {
		case row.IsOverdue:
			row.TimeLabel = "Overdue"
		case remindAt.Valid:
			row.TimeLabel = localTime(remindAt.Int64, now).Format("15:04")
		}
		return row, nil
	}, `SELECT todos.id, todos.title, todos.due_on, todos.remind_at, messages.sender_name, messages.conversation_id, `+planSourceColumns+`
         FROM todos LEFT JOIN messages ON messages.id = todos.from_message_id `+planSourceJoin+`
         WHERE (todos.due_on <= ?1 OR todos.remind_at < ?2) AND todos.done_at IS NULL AND todos.deleted_at IS NULL
           AND (todos.connection_id IS NULL OR todos.due_on >= ?3)
         ORDER BY todos.remind_at IS NOT NULL, todos.due_on, todos.remind_at, todos.created_at`,
		today.String(), endOfToday.Unix(), today.addDays(-importedOverdueDays).String())
}

func readTodosWithoutADate(runner sqlRunner) ([]PlanRow, error) {
	return queryAll(runner, func(rows *sql.Rows) (PlanRow, error) {
		var row PlanRow
		var senderName sql.NullString
		var service, importedKind, importedLabel string
		if err := rows.Scan(&row.ID, &row.Title, &senderName, &row.ConversationID, &service, &importedKind, &importedLabel); err != nil {
			return row, err
		}
		planDetail(&row, "To-do", senderName, service, importedKind, importedLabel)
		return row, nil
	}, `SELECT todos.id, todos.title, messages.sender_name, messages.conversation_id, `+planSourceColumns+`
         FROM todos LEFT JOIN messages ON messages.id = todos.from_message_id `+planSourceJoin+`
         WHERE todos.done_at IS NULL AND todos.deleted_at IS NULL AND todos.due_on IS NULL AND todos.remind_at IS NULL
         ORDER BY todos.created_at DESC LIMIT ?1`, MostRowsPerSection)
}

// readComingDays are the open to-dos and reminders from tomorrow to a week from today, by day.
func readComingDays(runner sqlRunner, now time.Time) ([]ComingDay, error) {
	today := dateOf(now)
	tomorrow := today.addDays(1)
	startOfTomorrow := time.Date(tomorrow.Year, tomorrow.Month, tomorrow.Day, 0, 0, 0, 0, now.Location())
	lastDay := today.addDays(7)
	type dayAndPlan struct {
		day  Date
		plan PlanRow
	}
	plans, err := queryAll(runner, func(rows *sql.Rows) (dayAndPlan, error) {
		var row PlanRow
		var dueOn, senderName sql.NullString
		var remindAt sql.NullInt64
		var service, importedKind, importedLabel string
		if err := rows.Scan(&row.ID, &row.Title, &dueOn, &remindAt, &senderName, &row.ConversationID, &service, &importedKind, &importedLabel); err != nil {
			return dayAndPlan{}, err
		}
		day := today
		if remindAt.Valid {
			day = dateOf(localTime(remindAt.Int64, now))
			row.IsReminder = true
			row.TimeLabel = localTime(remindAt.Int64, now).Format("15:04")
		} else if parsed, err := time.Parse(time.DateOnly, dueOn.String); err == nil {
			day = dateOf(parsed)
		}
		kind := "To-do"
		if row.IsReminder {
			kind = "Reminder"
		}
		planDetail(&row, kind, senderName, service, importedKind, importedLabel)
		return dayAndPlan{day, row}, nil
	}, `SELECT todos.id, todos.title, todos.due_on, todos.remind_at, messages.sender_name, messages.conversation_id, `+planSourceColumns+`
         FROM todos LEFT JOIN messages ON messages.id = todos.from_message_id `+planSourceJoin+`
         WHERE todos.done_at IS NULL AND todos.deleted_at IS NULL
           AND ((todos.remind_at IS NULL AND todos.due_on >= ?1 AND todos.due_on <= ?2) OR todos.remind_at >= ?3)
         ORDER BY COALESCE(todos.remind_at, unixepoch(todos.due_on)), todos.created_at`,
		tomorrow.String(), lastDay.String(), startOfTomorrow.Unix())
	if err != nil {
		return nil, err
	}
	slices.SortStableFunc(plans, func(first dayAndPlan, second dayAndPlan) int {
		return cmp.Compare(first.day.String(), second.day.String())
	})
	days := []ComingDay{}
	for _, item := range plans {
		if lastDay.before(item.day) || item.day.before(tomorrow) {
			continue
		}
		heading := dayHeading(item.day, today)
		if len(days) == 0 || days[len(days)-1].Heading != heading {
			days = append(days, ComingDay{Heading: heading})
		}
		days[len(days)-1].Plans = append(days[len(days)-1].Plans, item.plan)
	}
	return days, nil
}

// greeting is "Good morning, Lorenzo", with the first name the person sends mail as.
func greeting(runner sqlRunner, now time.Time) (string, error) {
	partOfDay := "Good evening"
	switch hour := now.Hour(); {
	case hour >= 5 && hour <= 11:
		partOfDay = "Good morning"
	case hour >= 12 && hour <= 17:
		partOfDay = "Good afternoon"
	}
	var name string
	found, err := queryOptional(runner,
		"SELECT display_name FROM sender_addresses WHERE display_name != '' ORDER BY rowid LIMIT 1", nil, &name)
	if err != nil {
		return "", err
	}
	if words := strings.Fields(name); found && len(words) > 0 {
		return partOfDay + ", " + words[0], nil
	}
	return partOfDay, nil
}

// readSignedOutConnections are the connections whose last sync ended in a problem only reconnecting fixes.
func readSignedOutConnections(runner sqlRunner) ([]SignedOutConnection, error) {
	connections, err := queryAll(runner, func(rows *sql.Rows) (SignedOutConnection, error) {
		var connection SignedOutConnection
		err := rows.Scan(&connection.ConnectionID, &connection.Service, &connection.Problem)
		if service, found := serviceWithID(connection.Service); found == nil {
			connection.Name = service.Name
		}
		return connection, err
	}, `SELECT id, service, sync_problem FROM connections
         WHERE sync_problem IS NOT NULL AND server_address != 'demo' ORDER BY created_at`)
	return keepRows(connections, func(connection SignedOutConnection) bool { return NeedsReconnecting(connection.Problem) }), err
}

func readNotSentEmails(runner sqlRunner) ([]NotSentEmail, error) {
	return queryAll(runner, func(rows *sql.Rows) (NotSentEmail, error) {
		var email NotSentEmail
		err := rows.Scan(&email.DraftID, &email.Subject, &email.SendProblem)
		if email.Subject == "" {
			email.Subject = "(no subject)"
		}
		return email, err
	}, "SELECT id, subject, send_problem FROM drafts WHERE send_problem != '' ORDER BY updated_at DESC")
}

// readNoReplyYet are sent emails nobody replied to, that asked for a reminder due before dueBefore.
// A reply is any later message in the conversation from someone else.
func readNoReplyYet(runner sqlRunner, dueBefore int64, now time.Time) ([]NoReplyYet, error) {
	return queryAll(runner, func(rows *sql.Rows) (NoReplyYet, error) {
		var email NoReplyYet
		var receivedAt int64
		err := rows.Scan(&email.MessageID, &email.ConversationID, &email.Recipients, &email.Subject, &receivedAt)
		email.Subject = shownSubject(email.Subject)
		email.TimeLabel = shortTimeLabel(receivedAt, now)
		return email, err
	}, `SELECT sent.id, sent.conversation_id, sent.recipients, sent.subject, sent.received_at
         FROM follow_ups JOIN messages AS sent ON sent.id = follow_ups.message_id
         WHERE follow_ups.due_at <= ?1
           AND NOT EXISTS (
               SELECT 1 FROM messages AS reply
               WHERE reply.conversation_id = sent.conversation_id AND reply.received_at > sent.received_at
                 AND reply.sender_address NOT IN (SELECT lower(email_address) FROM sender_addresses))
         ORDER BY follow_ups.due_at`, dueBefore)
}

// finishedTodo is "Finished: <title>" for the newest to-do made from the conversation and
// done since ?2, when no email of mine followed it.
const finishedTodo = `
    (SELECT 'Finished: ' || todos.title FROM todos JOIN messages AS made_from ON made_from.id = todos.from_message_id
     WHERE made_from.conversation_id = conversations.id AND todos.note_id IS NULL AND todos.deleted_at IS NULL
       AND todos.done_at >= ?2
       AND NOT EXISTS (SELECT 1 FROM messages AS mine WHERE mine.conversation_id = conversations.id
                       AND mine.received_at >= todos.done_at - 300
                       AND lower(mine.sender_address) IN (SELECT lower(email_address) FROM sender_addresses))
     ORDER BY todos.done_at DESC LIMIT 1)`

// readTodayRows are inbox conversations now (not put off) matching condition, which can use ?2 for since,
// newest first: who wrote, and detail (an SQL expression).
func readTodayRows(runner sqlRunner, condition string, detail string, since int64, now time.Time) ([]TodayRow, error) {
	return queryAll(runner, func(rows *sql.Rows) (TodayRow, error) {
		var row TodayRow
		var shownAt int64
		err := rows.Scan(&row.ConversationID, &row.Title, &row.Detail, &shownAt, &row.SenderLogo)
		row.TimeLabel = shortTimeLabel(shownAt, now)
		return row, err
	}, fmt.Sprintf(`SELECT conversations.id, newest.sender_name, %s, conversations.shown_at, %s
         FROM conversations JOIN messages AS newest ON newest.id = conversations.newest_message_id
         WHERE conversations.is_in_inbox = 1 AND conversations.shown_at <= ?1 AND NOT conversations.is_from_blocked_sender
           AND %s AND %s
         ORDER BY conversations.shown_at DESC LIMIT ?3`, detail, logoOfVerifiedSender, notInAnArchivedAccount, condition),
		now.Unix(), since, MostRowsPerSection)
}
