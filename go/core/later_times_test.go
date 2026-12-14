package core

import (
	"fmt"
	"testing"
	"time"
)

func typedLaterLabel(t *testing.T, words string) string {
	choice := typedLaterTime(words, thursdayMorning(t))
	if choice == nil {
		return ""
	}
	return choice.TimeLabel
}

func TestPresetsAreThisEveningTomorrowMorningSaturdayAndMonday(t *testing.T) {
	var labels []string
	for _, choice := range laterPresets(thursdayMorning(t)) {
		labels = append(labels, fmt.Sprintf("%s: %s", choice.Name, choice.TimeLabel))
	}
	expectStrings(t, labels,
		"Later today: Today, 18:00", "Tomorrow: Tomorrow, 09:00", "This weekend: Sat 5 Dec, 09:00", "Next week: Mon 7 Dec, 09:00")
}

func TestTypedDaysAndTimesAreUnderstood(t *testing.T) {
	for typed, want := range map[string]string{
		"sat 9am":          "Sat 5 Dec, 09:00",
		"saturday":         "Sat 5 Dec, 09:00",
		"fri 2pm":          "Tomorrow, 14:00",
		"thu":              "Thu 10 Dec, 09:00",
		"tomorrow 14:30":   "Tomorrow, 14:30",
		"3pm":              "Today, 15:00",
		"8am":              "Tomorrow, 08:00",
		"tonight":          "Today, 20:00",
		"12 dec":           "Sat 12 Dec, 09:00",
		"jan 5 noon":       "Tue 5 Jan 2027, 12:00",
		"1/3":              "Mon 1 Mar 2027, 09:00",
		"2026-12-24 16:00": "Thu 24 Dec, 16:00",
	} {
		expectEqual(t, typedLaterLabel(t, typed), want)
	}
}

func TestTypedAmountsCountFromNow(t *testing.T) {
	expectEqual(t, typedLaterLabel(t, "in 2 days"), "Sat 5 Dec, 10:15")
	expectEqual(t, typedLaterLabel(t, "in 3h"), "Today, 13:15")
	expectEqual(t, typedLaterLabel(t, "in 1 week"), "Thu 10 Dec, 10:15")
}

func TestWordsThatAreNotAFutureTimeGiveNothing(t *testing.T) {
	for _, typed := range []string{"someday", "25:00", "in 2 fortnights", ""} {
		expectEqual(t, typedLaterLabel(t, typed), "")
	}
}

func TestLaterUnderstandsOtherLanguages(t *testing.T) {
	now := thursdayMorning(t)
	for typed, after := range map[string]time.Duration{"tra 2 minuti": 2 * time.Minute, "in 2 hours": 2 * time.Hour, "dans 3 heures": 3 * time.Hour} {
		choice := typedLaterTime(typed, now)
		if choice == nil {
			t.Fatalf("%q not understood", typed)
		}
		expectEqual(t, choice.Until, now.Add(after).Truncate(time.Minute).Unix())
	}
	if typedLaterTime("domani alle 15", now) == nil || typedLaterTime("banana", now) != nil {
		t.Fatal("domani alle 15 or banana read wrongly")
	}
}
