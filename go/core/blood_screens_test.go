package core

import (
	"cmp"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"scritto/bloodanswers"
)

// Whole screens for the tests of the Blood port, read from one made-up mailbox: answers/data/core/sample.sqlite in its folder.

func sampleMailboxFile(t *testing.T) string {
	return filepath.Join(bloodanswers.AppFolder(t), "answers/data/core/sample.sqlite")
}

// sampleMailbox opens a copy of the made-up mailbox. With SCRITTO_BLOOD_ANSWERS set, a missing one is made; its ids are
// random, so it is kept as it is otherwise.
func sampleMailbox(t *testing.T) *sql.DB {
	t.Helper()
	if _, err := os.Stat(sampleMailboxFile(t)); err != nil {
		if os.Getenv("SCRITTO_BLOOD_ANSWERS") == "" {
			t.Skipf("no made-up mailbox: %v", err)
		}
		makeSampleMailbox(t)
	}
	file := filepath.Join(t.TempDir(), "sample.sqlite")
	if err := os.WriteFile(file, must[[]byte](t)(os.ReadFile(sampleMailboxFile(t))), 0o600); err != nil {
		t.Fatal(err)
	}
	database := must[*sql.DB](t)(openDatabase(file))
	t.Cleanup(func() { database.Close() })
	return database
}

func makeSampleMailbox(t *testing.T) {
	database := newTestDatabase(t)
	now := thursdayMorning(t)
	if err := createDemoMailbox(database, t.TempDir(), 40, now); err != nil {
		t.Fatal(err)
	}
	addEventsOfEveryKind(t, database, now)
	addPlansOfEveryKind(t, database, now)
	mustExec(t, database, "VACUUM INTO ?1", sampleMailboxFile(t))
}

// addEventsOfEveryKind adds many random events: overlapping, over midnight, of several days and repeating.
func addEventsOfEveryKind(t *testing.T, database *sql.DB, now time.Time) {
	random := newAnswers(20).random
	mustExec(t, database, `INSERT INTO calendar_accounts (id, provider, server_address, user_name, sync_problem, created_at)
		VALUES ('google-calendar', 'google', '', 'me@example.com', NULL, 1), ('own-server', 'caldav', 'https://dav.example', 'marco', 'Wrong password.', 2)`)
	mustExec(t, database, `INSERT INTO calendars (id, calendar_account_id, name, colour, is_read_only, created_at)
		VALUES ('shared', 'google-calendar', 'Shared', '#e08a00', 0, 5), ('holidays', 'google-calendar', 'Holidays', '#8e4ec6', 1, 6)`)
	for number := range 60 {
		startsAt := now.Unix() + (random.Int64N(60*96)-20*96)*900
		endsAt := startsAt + int64(pickNumber(random.IntN(5), 0, 900, 3_600, 7_200, 100_000))
		isAllDay := random.IntN(5) == 0
		if isAllDay {
			startsAt = allDaySeconds(dateOf(time.Unix(startsAt, 0)))
			endsAt = startsAt + random.Int64N(4)*86_400
		}
		mustExec(t, database, `INSERT INTO events (id, calendar_id, uid, title, starts_at, ends_at, is_all_day, time_zone, location, notes,
			repeat_rule, skipped_starts, is_changed_repeat, updated_at) VALUES (?1, ?2, ?1, ?3, ?4, ?5, ?6, ?7, ?8, ?9, ?10, ?11, ?12, 0)`,
			fmt.Sprintf("event-%02d", number), pick(random, "shared", "holidays"), fmt.Sprintf("Event %d", number), startsAt, endsAt, isAllDay,
			pick(random, "", "America/New_York", "Nowhere"), pick(random, "", "Room 2", "https://zoom.us/j/123"),
			pick(random, "", "Bring the plans", "Join https://meet.google.com/abc-defg-hij\n______________\nAgenda"),
			pick(random, "", "", "", "FREQ=DAILY;COUNT=5", "FREQ=WEEKLY;BYDAY=MO,WE,FR", "FREQ=MONTHLY"),
			fmt.Sprint(startsAt+86_400), random.IntN(8) == 0)
	}
}

// addPlansOfEveryKind adds many random to-dos, some imported or from an email, notes from before, a call that has ended,
// emails that wait for a reply and ones that couldn't be sent.
func addPlansOfEveryKind(t *testing.T, database *sql.DB, now time.Time) {
	random := newAnswers(22).random
	messageIDs := must[[]string](t)(queryStrings(database, "SELECT id FROM messages ORDER BY id"))
	today := dateOf(now)
	mustExec(t, database, `INSERT INTO connections (id, service, server_address, sync_problem, synced_at, created_at)
		VALUES ('jira', 'jira', 'https://studio.example', 'Jira refused the token. Connect again.', ?1, 5), ('unknown', 'trello', '', NULL, NULL, 6)`,
		now.Unix()-90_000)
	mustExec(t, database, "INSERT INTO todo_lists (id, name, colour, created_at) VALUES ('climbing', 'Climbing', '#e5484d', 1)")
	for number := range 60 {
		var dueOn, listID, fromMessageID, connectionID, importedKind *string
		var remindAt, doneAt *int64
		set := func(target **string, chance int, value string) {
			if random.IntN(chance) == 0 {
				*target = &value
			}
		}
		moment := func(target **int64, chance int, days int64) {
			if value := now.Unix() + random.Int64N(days*2*86_400) - days*86_400; random.IntN(chance) == 0 {
				*target = &value
			}
		}
		set(&dueOn, 2, today.addDays(random.IntN(24)-10).String())
		set(&listID, 4, "climbing")
		set(&fromMessageID, 3, messageIDs[random.IntN(len(messageIDs))])
		set(&connectionID, 4, pick(random, "jira", "unknown"))
		set(&importedKind, 2, pick(random, "issue", "review requested", "task"))
		moment(&remindAt, 4, 10)
		moment(&doneAt, 5, 5)
		mustExec(t, database, `INSERT INTO todos (id, title, notes, due_on, remind_at, list_id, from_message_id, connection_id, imported_id,
			imported_label, imported_kind, done_at, created_at) VALUES (?1, ?2, 'Notes', ?3, ?4, ?5, ?6, ?7, ?1, ?8, ?9, ?10, ?11)`,
			fmt.Sprintf("todo-%02d", number), fmt.Sprintf("Plan %d", number), dueOn, remindAt, listID, fromMessageID, connectionID,
			pick(random, "KS-1", "", "Jira"), importedKind, doneAt, now.Unix()-int64(number)*7_000)
	}
	for number := range 12 {
		noteID := must[string](t)(startNote(database, &messageIDs[random.IntN(len(messageIDs))], pick(random, "", "A passage.\n\n Another one."), now))
		mustExec(t, database, "UPDATE notes SET updated_at = ?2, event_id = ?3 WHERE id = ?1", noteID, now.Unix()-int64(number)*200_000,
			fmt.Sprintf("event-%02d", number))
	}
	for number, messageID := range messageIDs {
		if number%3 == 0 {
			mustExec(t, database, "INSERT INTO follow_ups (message_id, due_at) VALUES (?1, ?2)", messageID, now.Unix()+int64(number-15)*20_000)
		}
	}
	mustExec(t, database, `INSERT INTO drafts (id, sender_address_id, subject, send_problem, updated_at)
		SELECT 'not-sent-' || value, (SELECT min(id) FROM sender_addresses), CASE value WHEN 2 THEN '' ELSE 'Re: Plans' END, 'No connection.', value
		FROM (SELECT 1 AS value UNION SELECT 2 UNION SELECT 3)`)
}

func pickNumber(at int, from ...int) int { return from[at] }

// screenText is a screen as Blood writes it: a list is never null, and < > & stay as they are.
func screenText(t *testing.T, screen any) string {
	t.Helper()
	value := reflect.New(reflect.TypeOf(screen))
	value.Elem().Set(reflect.ValueOf(screen))
	fillNilLists(value.Elem())
	var written strings.Builder
	encoder := json.NewEncoder(&written)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(value.Interface()); err != nil {
		t.Fatal(err)
	}
	return strings.TrimSuffix(written.String(), "\n")
}

func fillNilLists(value reflect.Value) {
	switch value.Kind() {
	case reflect.Pointer:
		if !value.IsNil() {
			fillNilLists(value.Elem())
		}
	case reflect.Struct:
		for index := range value.NumField() {
			fillNilLists(value.Field(index))
		}
	case reflect.Slice:
		if value.IsNil() {
			value.Set(reflect.MakeSlice(value.Type(), 0, 0))
		}
		for index := range value.Len() {
			fillNilLists(value.Index(index))
		}
	}
}

func TestBloodAnswersScreens(t *testing.T) {
	database := sampleMailbox(t)
	start := thursdayMorning(t)
	answers := newAnswers(21)
	add := func(ask []string, screen any) {
		t.Helper()
		answers.add(ask, screenText(t, screen))
	}
	at := func(now time.Time) string { return fmt.Sprint(now.Unix()) }
	for week := range 6 {
		day := dateOf(start).addDays(week*7 - 7).String()
		add([]string{"calendar", at(start), "week", day}, must[CalendarScreen](t)(readCalendarScreen(database, CalendarView{Kind: "week", Day: day}, start)))
	}
	for _, day := range []string{"2026-11-20", "2026-12-31", "2027-01-01", "", "2026-02-10"} {
		add([]string{"calendar", at(start), "month", day}, must[CalendarScreen](t)(readCalendarScreen(database, CalendarView{Kind: "month", Day: day}, start)))
	}
	for hours := range 12 {
		now := start.Add(time.Duration(hours*31) * time.Hour)
		add([]string{"coming up", at(now)}, must[[]ComingUpEvent](t)(readComingUp(database, now, 12)))
	}
	for _, id := range must[[]string](t)(queryStrings(database, "SELECT id FROM events ORDER BY id")) {
		add([]string{"event", at(start), id}, must[*EventDetail](t)(readEventDetail(database, id, start)))
	}
	for _, listID := range append([]string{""}, must[[]string](t)(queryStrings(database, "SELECT id FROM todo_lists"))...) {
		var chosen *string
		if listID != "" {
			chosen = &listID
		}
		add([]string{"to-dos", at(start), listID}, must[TodoScreen](t)(readTodoScreen(database, chosen, start)))
	}
	for _, id := range must[[]string](t)(queryStrings(database, "SELECT id FROM todos ORDER BY id")) {
		add([]string{"to-do", at(start), id}, must[*TodoDetail](t)(readTodoDetail(database, id, start)))
	}
	for _, id := range must[[]string](t)(queryStrings(database, "SELECT id FROM conversations ORDER BY id")) {
		add([]string{"linked", at(start), id}, must[[]LinkedItem](t)(readLinkedToConversation(database, id, start)))
		add([]string{"issues to link", at(start), id}, must[[]LinkedItem](t)(readIssuesToLink(database, id)))
	}
	for _, search := range []string{"", " lisbon ", "nothing has this"} {
		add([]string{"notes", at(start), search}, must[NotesScreen](t)(readNotesScreen(database, search, start)))
	}
	for _, id := range must[[]string](t)(queryStrings(database, "SELECT id FROM notes ORDER BY id")) {
		add([]string{"note", at(start), id}, must[*NoteDetail](t)(readNoteDetail(database, id, start)))
	}
	for _, typed := range []string{"call Anna tomorrow 10", "", "a", "lunch friday 13:00 #home", "Lisbon", "meet Marco 9", "10:30", "review 15:15", "buy milk 4 dec", "the invoice today 23:30",
		"design", "write to Anna", "monday", "Kiko 14:00", "Immacolata 8 december 0:00", "e"} {
		for _, now := range []time.Time{start, start.Add(-7 * time.Hour)} {
			add([]string{"typed", at(now), typed}, must[QuickCapture](t)(readQuickCapture(database, typed, now)))
			add([]string{"more mail", at(now), typed}, must[[]InboxRow](t)(readMoreFoundMail(database, typed, 3, now)))
		}
	}
	for hours := range 10 {
		now := start.Add(time.Duration(hours*17) * time.Hour)
		add([]string{"plans", at(now)}, plansOfToday{must[string](t)(greeting(database, now)), must[[]PlanRow](t)(readTodosAndReminders(database, now)),
			must[[]PlanRow](t)(readTodosWithoutADate(database)), must[[]ComingDay](t)(readComingDays(database, now)),
			must[[]SignedOutConnection](t)(readSignedOutConnections(database)), must[[]NotSentEmail](t)(readNotSentEmails(database)),
			must[[]NoReplyYet](t)(readNoReplyYet(database, now.Unix(), now))})
	}
	days := func(count int) time.Time { return start.Add(time.Duration(count) * 24 * time.Hour) }
	for _, now := range []time.Time{start, days(-3), days(-1), start.Add(-40 * time.Hour), start.Add(9 * time.Hour), days(2)} {
		add([]string{"today", at(now)}, must[TodayScreen](t)(readTodayScreen(database, now)))
	}
	// From here on the mailbox changes, in Blood too.
	change := func(statement string) {
		mustExec(t, database, statement)
		answers.add([]string{"change", at(start), statement}, "done")
	}
	change("UPDATE messages SET later_until = received_at + 86400 WHERE mailbox = 'inbox' AND rowid % 5 = 0")
	change("UPDATE todos SET done_at = 1796280000 WHERE from_message_id IS NOT NULL AND rowid % 2 = 0")
	change("UPDATE messages SET is_read = 1 WHERE rowid % 3 = 0")
	change("INSERT INTO brand_logos (domain, logo_data_address) SELECT DISTINCT substr(sender_address, instr(sender_address, '@') + 1), 'data:logo' FROM messages WHERE true ON CONFLICT DO NOTHING")
	change("UPDATE messages SET sender_is_verified = 1 WHERE rowid % 2 = 0")
	change("UPDATE messages SET is_read = 0 WHERE received_at > 1796289300 - 172800 AND rowid % 2 = 0")
	change("UPDATE events SET alert_minutes_before = 60 WHERE rowid % 3 = 0")
	for count := range 5 {
		add([]string{"today", at(days(-count))}, must[TodayScreen](t)(readTodayScreen(database, days(-count))))
	}
	for hours := range 60 {
		now := start.Add(time.Duration(hours-40) * time.Hour)
		if hours == 20 {
			change("INSERT INTO settings (name, value) VALUES ('hold_new_senders', 'off')")
		}
		if hours == 45 {
			change("UPDATE accounts SET notifications_off = 1 WHERE rowid % 2 = 0")
		}
		due := must[[]DueNotification](t)(takeDueNotifications(database, now))
		slices.SortFunc(due, func(first DueNotification, second DueNotification) int {
			return cmp.Compare(first.NotificationID, second.NotificationID)
		})
		add([]string{"take notifications", at(now)}, due)
		add([]string{"next notification", at(now)}, must[*int64](t)(nextNotificationAt(database, now)))
	}
	bloodanswers.Check(t, "core/screens", answers.cases)
}

// plansOfToday is what Today shows besides mail and events.
type plansOfToday struct {
	Greeting          string                `json:"greeting"`
	TodosAndReminders []PlanRow             `json:"todosAndReminders"`
	WithoutADate      []PlanRow             `json:"withoutADate"`
	ComingDays        []ComingDay           `json:"comingDays"`
	SignedOut         []SignedOutConnection `json:"signedOut"`
	NotSent           []NotSentEmail        `json:"notSent"`
	NoReplyYet        []NoReplyYet          `json:"noReplyYet"`
}
