package core

import (
	"slices"
	"testing"
	"time"
)

func repeatStarts(t *testing.T, rule string, first string, from string, until string, skipped []int64) []string {
	rome, _ := time.LoadLocation("Europe/Rome")
	event := repeatingEvent{startsAt: zoned(t, first).Unix(), timeZone: rome, repeatRule: rule, skippedStarts: skipped}
	var labels []string
	for _, start := range startsBetween(event, zoned(t, from).Unix(), zoned(t, until).Unix()) {
		labels = append(labels, time.Unix(start, 0).In(rome).Format("Mon 2 Jan 15:04"))
	}
	return labels
}

func expectStrings(t *testing.T, got []string, want ...string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestWeeklyRepeatsFallOnTheChosenWeekdaysAtTheSameLocalTime(t *testing.T) {
	expectStrings(t, repeatStarts(t, "FREQ=WEEKLY;BYDAY=MO,TH", "2026-03-23T19:00:00", "2026-03-26T00:00:00", "2026-04-03T00:00:00", nil),
		"Thu 26 Mar 19:00", "Mon 30 Mar 19:00", "Thu 2 Apr 19:00")
}

func TestCountsEndsAndSkippedDaysStopOrDropRepeats(t *testing.T) {
	first, from, until := "2026-12-01T09:00:00", "2026-12-01T00:00:00", "2027-01-01T00:00:00"
	expectEqual(t, len(repeatStarts(t, "FREQ=DAILY;COUNT=3", first, from, until, nil)), 3)
	expectStrings(t, repeatStarts(t, "FREQ=DAILY;INTERVAL=2;UNTIL=20261205T235959Z", first, from, until, nil),
		"Tue 1 Dec 09:00", "Thu 3 Dec 09:00", "Sat 5 Dec 09:00")
	skipped := []int64{zoned(t, "2026-12-02T09:00:00").Unix()}
	expectStrings(t, repeatStarts(t, "FREQ=DAILY;COUNT=3", first, from, until, skipped), "Tue 1 Dec 09:00", "Thu 3 Dec 09:00")
}

func TestMonthlyRepeatsFindNthWeekdaysAndSkipShortMonths(t *testing.T) {
	from, until := "2026-01-01T00:00:00", "2026-05-01T00:00:00"
	expectStrings(t, repeatStarts(t, "FREQ=MONTHLY;BYDAY=-1FR", "2026-01-30T10:00:00", from, until, nil),
		"Fri 30 Jan 10:00", "Fri 27 Feb 10:00", "Fri 27 Mar 10:00", "Fri 24 Apr 10:00")
	expectStrings(t, repeatStarts(t, "FREQ=MONTHLY", "2026-01-31T10:00:00", from, until, nil), "Sat 31 Jan 10:00", "Tue 31 Mar 10:00")
}

func TestRulesWithUnknownPartsShowOnlyTheFirstTime(t *testing.T) {
	expectStrings(t, repeatStarts(t, "FREQ=DAILY;BYHOUR=9,17", "2026-12-01T09:00:00", "2026-12-01T00:00:00", "2026-12-31T00:00:00", nil),
		"Tue 1 Dec 09:00")
}

func TestLabelsSayHowOftenInWords(t *testing.T) {
	expectEqual(t, repeatLabel("FREQ=WEEKLY;BYDAY=MO,TH"), "Every week on Mon and Thu")
	expectEqual(t, repeatLabel("FREQ=MONTHLY;INTERVAL=2"), "Every 2 months")
	expectEqual(t, repeatLabel(""), "")
}
