package core

import (
	"testing"
	"time"
)

// BenchmarkScreenReads times what the window reads after a change, on a demo mailbox of
// 60,000 messages: go test -run '^$' -bench ScreenReads ./core
func BenchmarkScreenReads(b *testing.B) {
	scritto, err := OpenScritto(b.TempDir())
	if err != nil {
		b.Fatal(err)
	}
	now := time.Date(2026, 12, 3, 10, 15, 0, 0, time.Local)
	scritto.PretendTheTimeIs(now)
	if err := scritto.AddDemoMailbox(60_000); err != nil {
		b.Fatal(err)
	}
	reads := []struct {
		name string
		read func() error
	}{
		{"Sidebar", func() error { _, err := readSidebarScreen(scritto.screens, now); return err }},
		{"Today", func() error { _, err := readTodayScreen(scritto.screens, now); return err }},
		{"Inbox", func() error {
			_, err := readInboxScreen(scritto.screens, InboxFilters{}, 0, 100, now)
			return err
		}},
		{"AllMail", func() error {
			_, err := readInboxScreen(scritto.screens, InboxFilters{View: InboxViewArchivedAccount}, 0, 100, now)
			return err
		}},
		{"Later", func() error {
			_, err := readInboxScreen(scritto.screens, InboxFilters{View: InboxViewLater}, 0, 100, now)
			return err
		}},
		{"Search", func() error {
			_, err := readInboxScreen(scritto.screens, InboxFilters{SearchText: "quote"}, 0, 100, now)
			return err
		}},
		{"FilterChoices", func() error { _, err := readFilterChoices(scritto.screens, "", now); return err }},
		{"Todo", func() error { _, err := readTodoScreen(scritto.screens, nil, now); return err }},
	}
	for _, screen := range reads {
		b.Run(screen.name, func(b *testing.B) {
			for b.Loop() {
				if err := screen.read(); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
