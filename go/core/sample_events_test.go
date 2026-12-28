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
	if _, err := scritto.changes.Exec(`INSERT INTO todos (id, title, created_at) VALUES ('my-todo', 'My own to-do', 0)`); err != nil {
		t.Fatal(err)
	}
	for _, demo := range must[[]string](t)(queryStrings(scritto.changes, "SELECT id FROM accounts WHERE provider = 'demo'")) {
		if err := scritto.RemoveAccount(demo); err != nil {
			t.Fatal(err)
		}
	}
	for _, table := range []string{"notes", "connections", "todo_lists"} {
		if left := must[[]string](t)(queryStrings(scritto.changes, "SELECT id FROM "+table)); len(left) != 0 {
			t.Errorf("the sample %s should go, %d are left", table, len(left))
		}
	}
	if todos := must[[]string](t)(queryStrings(scritto.changes, "SELECT title FROM todos")); len(todos) != 1 || todos[0] != "My own to-do" {
		t.Errorf("only my own to-do should stay, not %v", todos)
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

func TestCalendarIsOfferedForGmailWithoutOne(t *testing.T) {
	scritto := must[*Scritto](t)(OpenScritto(t.TempDir()))
	accountID := must[string](t)(insertAccount(scritto.changes, MailServer{Provider: "gmail", EmailAddress: "me@gmail.com"}))
	offers := must[[]CalendarOffer](t)(readCalendarOffers(scritto.changes))
	if len(offers) != 1 || offers[0].EmailAddress != "me@gmail.com" {
		t.Fatalf("the Gmail calendar should be offered, not %v", offers)
	}
	must[string](t)(insertCalendarAccount(scritto.changes, "google", "", "Me@gmail.com"))
	if offers := must[[]CalendarOffer](t)(readCalendarOffers(scritto.changes)); len(offers) != 0 {
		t.Errorf("a calendar already in Scritto isn't offered again: %v", offers)
	}
	scritto.changes.Exec("DELETE FROM calendar_accounts")
	if err := scritto.DeclineCalendarOffer(accountID); err != nil {
		t.Fatal(err)
	}
	if offers := must[[]CalendarOffer](t)(readCalendarOffers(scritto.changes)); len(offers) != 0 {
		t.Errorf("a declined offer stays away: %v", offers)
	}
}
