package core

import (
	"testing"
	"time"
)

func TestReadFilterDate(t *testing.T) {
	now := time.Date(2026, time.December, 11, 16, 0, 0, 0, time.UTC)
	cases := []struct {
		typed, first, afterLast string
	}{
		{"1 dec", "2026-12-01", "2026-12-02"},
		{"1 dic", "2026-12-01", "2026-12-02"},
		{"1 dicembre", "2026-12-01", "2026-12-02"},
		{"dec 1", "2026-12-01", "2026-12-02"},
		{"25 december", "2025-12-25", "2025-12-26"},
		{"3 marzo 2024", "2024-03-03", "2024-03-04"},
		{"today", "2026-12-11", "2026-12-12"},
		{"ieri", "2026-12-10", "2026-12-11"},
		{"last week", "2026-11-30", "2026-12-07"},
		{"settimana scorsa", "2026-11-30", "2026-12-07"},
		{"last month", "2026-11-01", "2026-12-01"},
		{"il mese scorso", "2026-11-01", "2026-12-01"},
		{"this year", "2026-01-01", "2027-01-01"},
		{"2017", "2017-01-01", "2018-01-01"},
		{"march 2024", "2024-03-01", "2024-04-01"},
		{"marzo", "2026-03-01", "2026-04-01"},
		{"2025-06-30", "2025-06-30", "2025-07-01"},
	}
	for _, each := range cases {
		date, ok := ReadFilterDate(each.typed, now)
		if !ok {
			t.Errorf("%q: not read as a date", each.typed)
			continue
		}
		if date.First.String() != each.first || date.AfterLast.String() != each.afterLast {
			t.Errorf("%q: %s to %s, want %s to %s", each.typed, date.First, date.AfterLast, each.first, each.afterLast)
		}
	}
	for _, typed := range []string{"anna", "invoice", "1", "ma", "32 dec"} {
		if _, ok := ReadFilterDate(typed, now); ok {
			t.Errorf("%q read as a date", typed)
		}
	}
}

func TestFilterSuggestionsForADate(t *testing.T) {
	scritto := must[*Scritto](t)(OpenScritto(t.TempDir()))
	now := time.Date(2026, time.December, 11, 16, 0, 0, 0, time.UTC)
	suggestions, err := filterSuggestions(scritto.screens, "1 dic", now)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"1 December 2026 · on that day", "after:1 dic · since 1 December", "before:1 dic · until 1 December"}
	if len(suggestions) != len(want) {
		t.Fatalf("got %+v", suggestions)
	}
	for index, suggestion := range suggestions {
		if got := suggestion.Title + " · " + suggestion.Detail; got != want[index] {
			t.Errorf("got %q, want %q", got, want[index])
		}
	}
}
