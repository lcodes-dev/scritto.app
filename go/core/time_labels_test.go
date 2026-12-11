package core

import (
	"testing"
	"time"
)

func zoned(t *testing.T, text string) time.Time {
	t.Helper()
	rome, err := time.LoadLocation("Europe/Rome")
	if err != nil {
		t.Fatal(err)
	}
	moment, err := time.ParseInLocation("2006-01-02T15:04:05", text, rome)
	if err != nil {
		t.Fatal(err)
	}
	return moment
}

func thursdayMorning(t *testing.T) time.Time { return zoned(t, "2026-12-03T10:15:00") }

func expectEqual[Value comparable](t *testing.T, got Value, want Value) {
	t.Helper()
	if got != want {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestShortLabelsGetLessPreciseAsMailGetsOlder(t *testing.T) {
	now := thursdayMorning(t)
	seconds := func(text string) int64 { return zoned(t, text).Unix() }
	expectEqual(t, shortTimeLabel(seconds("2026-12-03T09:41:00"), now), "09:41")
	expectEqual(t, shortTimeLabel(seconds("2026-12-02T22:00:00"), now), "Yesterday")
	expectEqual(t, shortTimeLabel(seconds("2026-11-30T08:00:00"), now), "Mon")
	expectEqual(t, shortTimeLabel(seconds("2026-03-14T08:00:00"), now), "14 Mar")
	expectEqual(t, shortTimeLabel(seconds("2025-03-14T08:00:00"), now), "14 Mar 2025")
}

func TestDaySectionsGroupRecentDaysThenMonths(t *testing.T) {
	now := thursdayMorning(t)
	seconds := func(text string) int64 { return zoned(t, text).Unix() }
	expectEqual(t, daySectionLabel(seconds("2026-12-03T07:00:00"), now), "Today")
	expectEqual(t, daySectionLabel(seconds("2026-12-02T07:00:00"), now), "Yesterday")
	expectEqual(t, daySectionLabel(seconds("2026-11-29T07:00:00"), now), "Earlier this week")
	expectEqual(t, daySectionLabel(seconds("2026-11-02T07:00:00"), now), "November")
	expectEqual(t, daySectionLabel(seconds("2025-11-02T07:00:00"), now), "November 2025")
}

func TestLongDateNamesTheWeekdayDayAndMonth(t *testing.T) {
	expectEqual(t, longDateLabel(thursdayMorning(t)), "Thursday 3 December")
}

func TestDayLabelsNameNearDaysAndDateFarOnes(t *testing.T) {
	today, _ := parseDate("2026-12-03")
	label := func(text string) string {
		day, _ := parseDate(text)
		return dayLabel(day, today)
	}
	expectEqual(t, label("2026-12-03"), "Today")
	expectEqual(t, label("2026-12-04"), "Tomorrow")
	expectEqual(t, label("2026-12-02"), "Yesterday")
	expectEqual(t, label("2026-12-07"), "Mon")
	expectEqual(t, label("2026-11-30"), "Mon 30 Nov")
	expectEqual(t, label("2027-01-05"), "Tue 5 Jan 2027")
}
