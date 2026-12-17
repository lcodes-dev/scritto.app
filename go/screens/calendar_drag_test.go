package screens

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"scritto/core"
)

func TestDraggingDownAnEmptyDayAddsAnEventInQuarterHours(t *testing.T) {
	scritto, err := core.OpenScritto(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := scritto.EnterLicence(ctx, testLicenceCode); err != nil {
		t.Fatal(err)
	}
	if err := scritto.AddDemoMailbox(5); err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTesterWith(AppView(ctx, scritto), 1280, 860, ui.TesterOptions{Now: time.Now()})
	tt.Frame()
	tt.Key(ui.Cmd, ui.Key4)
	tt.Advance(300 * time.Millisecond)

	var today core.CalendarDay
	for _, day := range calendarScreen.Peek().Days {
		if day.IsToday {
			today = day
		}
	}
	hour, found := tt.Find(fmt.Sprintf("Add an event on %s %s at 10:00", today.WeekdayLabel, today.NumberLabel))
	if !found {
		t.Fatal("no 10:00 slot today")
	}
	x := hour.X + hour.W/2
	from := ui.Point{X: x, Y: hour.Y + 17*minuteHeight}
	tt.Drag(from, ui.Point{X: x, Y: from.Y + 60*minuteHeight})
	tt.Advance(300 * time.Millisecond)

	eventID := store.shownEventID.Peek()
	if eventID == "" {
		t.Fatal("the new event didn't open")
	}
	detail, err := scritto.ReadEventDetail(eventID)
	if err != nil {
		t.Fatal(err)
	}
	if detail.Starts != "10:15" || detail.Ends != "11:30" {
		t.Fatalf("the event runs %s–%s, not 10:15–11:30", detail.Starts, detail.Ends)
	}

	tt.Key(0, ui.KeyEscape)
	tt.Advance(300 * time.Millisecond)
	eventsToday := func() int {
		for _, day := range calendarScreen.Peek().Days {
			if day.IsToday {
				return len(day.TimedEvents)
			}
		}
		return 0
	}
	before := eventsToday()
	if err := tt.Click(fmt.Sprintf("Add an event on %s %s at 14:00", today.WeekdayLabel, today.NumberLabel)); err != nil {
		t.Fatal(err)
	}
	tt.Advance(300 * time.Millisecond)
	detail, err = scritto.ReadEventDetail(store.shownEventID.Peek())
	if err != nil {
		t.Fatal(err)
	}
	if detail.Starts != "14:30" || detail.Ends != "15:30" {
		t.Fatalf("a click halfway down 14:00 adds %s–%s, not 14:30–15:30", detail.Starts, detail.Ends)
	}
	if added := eventsToday() - before; added != 1 {
		t.Fatalf("a click added %d events, not 1", added)
	}
}
