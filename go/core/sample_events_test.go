package core

import "testing"

func TestRemovingTheDemoMailTakesItsSampleEvents(t *testing.T) {
	scritto := must[*Scritto](t)(OpenScritto(t.TempDir()))
	if err := scritto.AddDemoMailbox(20); err != nil {
		t.Fatal(err)
	}
	personal := must[[]string](t)(queryStrings(scritto.changes, "SELECT id FROM calendars WHERE name = 'Personal'"))[0]
	if _, err := scritto.changes.Exec(`INSERT INTO events (id, calendar_id, uid, title, starts_at, ends_at, updated_at)
         VALUES ('mine', ?1, 'mine-uid', 'My own event', 0, 3600, 0)`, personal); err != nil {
		t.Fatal(err)
	}
	demo := must[[]string](t)(queryStrings(scritto.changes, "SELECT id FROM accounts WHERE provider = 'demo'"))[0]
	if err := scritto.RemoveAccount(demo); err != nil {
		t.Fatal(err)
	}
	titles := must[[]string](t)(queryStrings(scritto.changes, "SELECT title FROM events"))
	if len(titles) != 1 || titles[0] != "My own event" {
		t.Errorf("only my own event should stay, not %v", titles)
	}
	calendars := must[[]string](t)(queryStrings(scritto.changes, "SELECT name FROM calendars"))
	if len(calendars) != 1 || calendars[0] != "Personal" {
		t.Errorf("only the calendar with my event should stay, not %v", calendars)
	}
}
