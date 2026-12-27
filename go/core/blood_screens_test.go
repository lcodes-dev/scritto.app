package core

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"scritto/bloodanswers"
)

// Whole screens for the tests of the Blood port, read from one made-up mailbox: blood/answers/data/core/sample.sqlite.

const sampleMailboxFile = "../../blood/answers/data/core/sample.sqlite"

// sampleMailbox opens a copy of the made-up mailbox. With SCRITTO_BLOOD_ANSWERS set, a missing one is made; its ids are
// random, so it is kept as it is otherwise.
func sampleMailbox(t *testing.T) *sql.DB {
	t.Helper()
	if _, err := os.Stat(sampleMailboxFile); err != nil {
		if os.Getenv("SCRITTO_BLOOD_ANSWERS") == "" {
			t.Skipf("no made-up mailbox: %v", err)
		}
		makeSampleMailbox(t)
	}
	file := filepath.Join(t.TempDir(), "sample.sqlite")
	if err := os.WriteFile(file, must[[]byte](t)(os.ReadFile(sampleMailboxFile)), 0o600); err != nil {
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
	mustExec(t, database, "VACUUM INTO ?1", sampleMailboxFile)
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
	bloodanswers.Check(t, "core/screens", answers.cases)
}
