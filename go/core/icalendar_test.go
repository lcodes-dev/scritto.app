package core

import (
	"slices"
	"strings"
	"testing"
	"time"
)

const romeEvent = "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//Other app//EN\r\n" +
	"BEGIN:VEVENT\r\nUID:call-with-kiko\r\nDTSTART;TZID=Europe/Rome:20261203T150000\r\n" +
	"DTEND;TZID=Europe/Rome:20261203T154500\r\nSUMMARY:Call with Kiko\\, phase 2\r\n" +
	"LOCATION:Google Meet\r\nDESCRIPTION:Launch date\\nPrice lists\r\nATTENDEE;CN=Anna:mailto:anna@kiko.example\r\n" +
	"BEGIN:VALARM\r\nACTION:DISPLAY\r\nTRIGGER:-PT10M\r\nEND:VALARM\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"

func utcSeconds(text string) int64 {
	moment, _ := time.Parse("2006-01-02T15:04:05", text)
	return moment.Unix()
}

func TestAnEventIsReadWithItsZoneTextAndAlert(t *testing.T) {
	calendar, _ := parseCalendar(romeEvent)
	events := eventsIn(calendar, time.UTC)
	expectEqual(t, len(events), 1)
	event := events[0]
	expectEqual(t, event.title, "Call with Kiko, phase 2")
	expectEqual(t, event.notes, "Launch date\nPrice lists")
	expectEqual(t, event.startsAt, zoned(t, "2026-12-03T15:00:00").Unix())
	expectEqual(t, event.endsAt-event.startsAt, int64(45*60))
	expectEqual(t, event.timeZone, "Europe/Rome")
	expectEqual(t, *event.alertMinutesBefore, int64(10))
	expectEqual(t, event.isAllDay, false)
}

func TestAllDayEventsLastUntilTheDayAfterByDefault(t *testing.T) {
	rome, _ := time.LoadLocation("Europe/Rome")
	calendar, _ := parseCalendar("BEGIN:VCALENDAR\nBEGIN:VEVENT\nUID:x\nDTSTART;VALUE=DATE:20261208\nSUMMARY:Holiday\nEND:VEVENT\nEND:VCALENDAR\n")
	event := eventsIn(calendar, rome)[0]
	expectEqual(t, event.isAllDay, true)
	expectEqual(t, allDayDate(event.startsAt).String(), "2026-12-08")
	expectEqual(t, allDayDate(event.endsAt).String(), "2026-12-09")
}

func TestRepeatsChangedOnTheirOwnAreSkippedInTheSeries(t *testing.T) {
	text := "BEGIN:VCALENDAR\nBEGIN:VEVENT\nUID:gym\nDTSTART:20261130T180000Z\nDURATION:PT1H\n" +
		"RRULE:FREQ=WEEKLY;BYDAY=MO,TH;UNTIL=20261231T235959Z\nEXDATE:20261207T180000Z\nSUMMARY:Gym\nEND:VEVENT\n" +
		"BEGIN:VEVENT\nUID:gym\nRECURRENCE-ID:20261203T180000Z\nDTSTART:20261203T190000Z\nDTEND:20261203T200000Z\n" +
		"SUMMARY:Gym later\nEND:VEVENT\nEND:VCALENDAR\n"
	calendar, _ := parseCalendar(text)
	events := eventsIn(calendar, time.UTC)
	series := events[0]
	expectEqual(t, series.repeatRule, "FREQ=WEEKLY;BYDAY=MO,TH;UNTIL=20261231T235959Z")
	expectEqual(t, *series.repeatsUntil, utcSeconds("2026-12-31T23:59:59"))
	if !slices.Equal(series.skippedStarts, []int64{utcSeconds("2026-12-07T18:00:00"), utcSeconds("2026-12-03T18:00:00")}) {
		t.Error(series.skippedStarts)
	}
	expectEqual(t, events[1].isChangedRepeat, true)
	expectEqual(t, events[1].title, "Gym later")
}

func TestChangingAnEventKeepsWhatScrittoDoesNotShow(t *testing.T) {
	ten := int64(10)
	changed := calendarTextFor(eventToWrite{
		uid: "call-with-kiko", title: "Call with Kiko",
		startsAt: utcSeconds("2026-12-04T09:00:00"), endsAt: utcSeconds("2026-12-04T09:30:00"),
		notes: "Launch date", alertMinutesBefore: &ten,
	}, romeEvent, time.Unix(utcSeconds("2026-12-03T10:00:00"), 0))
	for _, expected := range []string{"ATTENDEE;CN=Anna:mailto:anna@kiko.example\r\n", "DTSTART:20261204T090000Z\r\n", "PRODID:-//Other app//EN"} {
		if !strings.Contains(changed, expected) {
			t.Error(expected)
		}
	}
	if strings.Contains(changed, "LOCATION") {
		t.Error("location kept")
	}
	expectEqual(t, strings.Count(changed, "BEGIN:VALARM"), 1)
	calendar, _ := parseCalendar(changed)
	event := eventsIn(calendar, time.UTC)[0]
	expectEqual(t, event.title, "Call with Kiko")
	expectEqual(t, event.endsAt-event.startsAt, int64(30*60))
}

func TestLongLinesAreFoldedAndReadBackWhole(t *testing.T) {
	title := "A very long event title that goes on and on, past the seventy-five bytes a line may have"
	start, _ := parseDate("2026-12-08")
	end, _ := parseDate("2026-12-09")
	text := calendarTextFor(eventToWrite{uid: "long", title: title, startsAt: allDaySeconds(start), endsAt: allDaySeconds(end), isAllDay: true},
		"", time.Unix(0, 0))
	for _, line := range strings.Split(strings.TrimSuffix(text, "\r\n"), "\r\n") {
		if len(line) > 75 {
			t.Error(line)
		}
	}
	if !strings.Contains(text, "DTSTART;VALUE=DATE:20261208") {
		t.Error(text)
	}
	calendar, _ := parseCalendar(text)
	event := eventsIn(calendar, time.UTC)[0]
	expectEqual(t, event.title, title)
	expectEqual(t, event.isAllDay, true)
}
