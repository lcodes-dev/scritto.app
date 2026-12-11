package core

import (
	"slices"
	"testing"
	"time"
)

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

func TestFilterSuggestionsWhileTypingADate(t *testing.T) {
	scritto := must[*Scritto](t)(OpenScritto(t.TempDir()))
	now := time.Date(2026, time.December, 11, 16, 0, 0, 0, time.UTC)
	cases := map[string][]string{
		"last week":      {"the week of 30 November 2026 · 30 Nov – 6 Dec 2026", "after:last week · since 30 November", "before:last week · until 6 December"},
		"mese scorso":    {"November 2026 · 1 – 30 Nov 2026", "after:mese scorso · since 1 November", "before:mese scorso · until 30 November"},
		"last w":         {"the week of 30 November 2026 · 30 Nov – 6 Dec 2026"},
		"after:last m":   {"after:last month · since 1 November"},
		"before:2017":    {"before:2017 · until 31 December 2017"},
		"on:settimana s": {"the week of 30 November 2026 · 30 Nov – 6 Dec 2026"},
	}
	for typed, want := range cases {
		suggestions, err := filterSuggestions(scritto.screens, typed, now)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, suggestion := range suggestions {
			got = append(got, suggestion.Title+" · "+suggestion.Detail)
		}
		if !slices.Equal(got, want) {
			t.Errorf("%q: got %q, want %q", typed, got, want)
		}
	}
}
