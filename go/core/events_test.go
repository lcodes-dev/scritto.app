package core

import (
	"database/sql"
	"testing"
)

func addTestEvent(t *testing.T, database *sql.DB, title string, day string, starts string) string {
	t.Helper()
	return must[string](t)(addEvent(database, NewEvent{Title: title, Day: day, Starts: starts}, thursdayMorning(t)))
}

func TestSavingAnEventMovesItAndKeepsAllDayDays(t *testing.T) {
	database := newTestDatabase(t)
	call := addTestEvent(t, database, "Call with Kiko", "2026-12-03", "15:00")
	detail := must[*EventDetail](t)(readEventDetail(database, call, thursdayMorning(t)))
	ten := int64(10)
	if err := saveEvent(database, call, EventChanges{
		CalendarID: detail.CalendarID, Title: "Call with Kiko, phase 2", Day: "2026-12-04",
		Starts: "23:30", Ends: "00:15", Location: "Google Meet", AlertMinutesBefore: &ten,
	}, thursdayMorning(t)); err != nil {
		t.Fatal(err)
	}
	var startsAt, endsAt int64
	database.QueryRow("SELECT starts_at, ends_at FROM events WHERE id = ?1", call).Scan(&startsAt, &endsAt)
	expectEqual(t, startsAt, zoned(t, "2026-12-04T23:30:00").Unix())
	expectEqual(t, endsAt, zoned(t, "2026-12-05T00:15:00").Unix())
	detail = must[*EventDetail](t)(readEventDetail(database, call, thursdayMorning(t)))
	expectEqual(t, detail.DayLabel, "Tomorrow")
	expectEqual(t, *detail.AlertMinutesBefore, int64(10))
}

func TestBlockTimePutsTheTodoInTheCalendarAtTheNextHour(t *testing.T) {
	database := newTestDatabase(t)
	mustExec(t, database, "INSERT INTO todos (id, title, due_on, created_at) VALUES ('t1', 'Estimate the B2B area', '2026-12-03', 0)")
	eventID := must[string](t)(blockTimeForTodo(database, "t1", thursdayMorning(t)))
	detail := must[*EventDetail](t)(readEventDetail(database, eventID, thursdayMorning(t)))
	expectEqual(t, detail.Starts, "11:00")
	expectEqual(t, detail.Ends, "12:00")
	expectEqual(t, detail.Todo.Title, "Estimate the B2B area")
}

func TestAddingAnEventKeepsTheEndItWasGiven(t *testing.T) {
	database := newTestDatabase(t)
	standup := must[string](t)(addEvent(database, NewEvent{Title: "Standup", Day: "2026-12-03", Starts: "09:15", Ends: "09:45"}, thursdayMorning(t)))
	detail := must[*EventDetail](t)(readEventDetail(database, standup, thursdayMorning(t)))
	expectEqual(t, detail.Starts, "09:15")
	expectEqual(t, detail.Ends, "09:45")
	late := must[string](t)(addEvent(database, NewEvent{Title: "Late", Day: "2026-12-03", Starts: "23:30", Ends: "24:00"}, thursdayMorning(t)))
	var endsAt int64
	database.QueryRow("SELECT ends_at FROM events WHERE id = ?1", late).Scan(&endsAt)
	expectEqual(t, endsAt, zoned(t, "2026-12-04T00:00:00").Unix())
	if _, err := addEvent(database, NewEvent{Title: "Backwards", Day: "2026-12-03", Starts: "10:00", Ends: "09:00"}, thursdayMorning(t)); err == nil {
		t.Fatal("an event ending before it starts was added")
	}
}
