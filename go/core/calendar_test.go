package core

import (
	"database/sql"
	"testing"
)

func testWeek(t *testing.T, database *sql.DB) CalendarScreen {
	return must[CalendarScreen](t)(readCalendarScreen(database, CalendarView{Kind: "week", Day: "2026-12-03"}, thursdayMorning(t)))
}

func TestTheWeekShowsEventsOnTheirDaysFromMonday(t *testing.T) {
	database := newTestDatabase(t)
	addTestEvent(t, database, "Call with Kiko", "2026-12-03", "15:00")
	addTestEvent(t, database, "Immacolata", "2026-12-08", "")
	addTestEvent(t, database, "Lunch with parents", "2026-12-06", "12:30")
	screen := testWeek(t, database)
	expectEqual(t, screen.Title, "30 Nov – 6 Dec 2026")
	expectEqual(t, len(screen.Days), 7)
	expectEqual(t, screen.Days[0].WeekdayLabel, "Mon")
	thursday := screen.Days[3]
	expectEqual(t, thursday.IsToday, true)
	expectEqual(t, *thursday.NowMinute, 10*60+15)
	expectEqual(t, thursday.TimedEvents[0].Title, "Call with Kiko")
	expectEqual(t, thursday.TimedEvents[0].TimeLabel, "15:00–16:00")
	expectEqual(t, thursday.TimedEvents[0].TopMinute, 15*60)
	expectEqual(t, screen.Days[6].TimedEvents[0].Title, "Lunch with parents")
	for _, day := range screen.Days {
		expectEqual(t, len(day.AllDayEvents), 0)
	}
	expectEqual(t, screen.Calendars[0].Name, "Calendar")
	expectEqual(t, screen.Calendars[0].Detail, "On this computer")
}

func TestOverlappingEventsSitSideBySide(t *testing.T) {
	database := newTestDatabase(t)
	addTestEvent(t, database, "Design review", "2026-12-03", "09:00")
	addTestEvent(t, database, "Call", "2026-12-03", "09:30")
	addTestEvent(t, database, "Lunch", "2026-12-03", "12:30")
	var lanes []string
	for _, event := range testWeek(t, database).Days[3].TimedEvents {
		lanes = append(lanes, event.Title+" "+string(rune('0'+event.Lane))+"/"+string(rune('0'+event.LaneCount)))
	}
	expectStrings(t, lanes, "Design review 0/2", "Call 1/2", "Lunch 0/1")
}

func TestRepeatingEventsShowEveryTimeInTheView(t *testing.T) {
	database := newTestDatabase(t)
	gym := addTestEvent(t, database, "Gym", "2026-11-30", "19:00")
	mustExec(t, database, "UPDATE events SET repeat_rule = 'FREQ=WEEKLY;BYDAY=MO,TH', time_zone = 'Europe/Rome' WHERE id = ?1", gym)
	var gymDays []string
	for _, day := range testWeek(t, database).Days {
		if len(day.TimedEvents) > 0 {
			gymDays = append(gymDays, day.WeekdayLabel)
		}
	}
	expectStrings(t, gymDays, "Mon", "Thu")
	detail := must[*EventDetail](t)(readEventDetail(database, gym, thursdayMorning(t)))
	expectEqual(t, detail.RepeatLabel, "Every week on Mon and Thu")
	expectEqual(t, detail.CanBeChanged, false)
}

func TestComingUpListsTheNextEventsFromNow(t *testing.T) {
	database := newTestDatabase(t)
	addTestEvent(t, database, "Breakfast", "2026-12-03", "08:00")
	addTestEvent(t, database, "Call with Kiko", "2026-12-03", "15:00")
	addTestEvent(t, database, "Immacolata", "2026-12-08", "")
	var labels []string
	for _, event := range must[[]ComingUpEvent](t)(readComingUp(database, thursdayMorning(t), 4)) {
		labels = append(labels, event.Title+" | "+event.DayHeading+" | "+event.TimeLabel)
	}
	expectStrings(t, labels, "Call with Kiko | Today | 15:00", "Immacolata | Tuesday 8 December | All day")
}
