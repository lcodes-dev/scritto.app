package core

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
)

const callWithKikoPath = "/calendars/me/work/call.ics"

func callWithKiko(day string, title string) string {
	day = strings.ReplaceAll(day, "-", "")
	return "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//Other app//EN\r\nBEGIN:VEVENT\r\nUID:call-with-kiko\r\n" +
		"DTSTART:" + day + "T140000Z\r\nDTEND:" + day + "T144500Z\r\nSUMMARY:" + title + "\r\n" +
		"ATTENDEE;CN=Anna:mailto:anna@kiko.example\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"
}

func gymEveryDay(day string) string {
	day = strings.ReplaceAll(day, "-", "")
	return "BEGIN:VCALENDAR\r\nBEGIN:VEVENT\r\nUID:gym\r\nDTSTART:" + day + "T180000Z\r\nDURATION:PT1H\r\n" +
		"RRULE:FREQ=DAILY;COUNT=30\r\nSUMMARY:Gym\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"
}

type calendarSyncSetup struct {
	t       *testing.T
	scritto *Scritto
	server  *fakeCalendarServer
	today   string
}

func signedInToCalendars(t *testing.T) calendarSyncSetup {
	server := startFakeCalendarServer(t)
	scritto := must[*Scritto](t)(OpenScritto(filepath.Join(t.TempDir(), "profile")))
	scritto.KeepPasswordsInMemory()
	today := scritto.Today()
	server.putEvent(callWithKikoPath, callWithKiko(today, "Call with Kiko"))
	server.putEvent("/calendars/me/work/gym.ics", gymEveryDay(today))
	err := scritto.AddCalendarAccount(context.Background(), NewCalendarAccount{Provider: "caldav",
		UserName: fakeCalendarUserName, Password: fakeMailPassword, ServerAddress: server.address})
	if err != nil {
		t.Fatal(err)
	}
	return calendarSyncSetup{t: t, scritto: scritto, server: server, today: today}
}

func (setup calendarSyncSetup) week() CalendarScreen {
	return must[CalendarScreen](setup.t)(setup.scritto.ReadCalendarScreen(CalendarView{Kind: "week", Day: setup.today}))
}

func (setup calendarSyncSetup) eventsToday() []ShownEvent {
	for _, day := range setup.week().Days {
		if day.IsToday {
			return day.TimedEvents
		}
	}
	return nil
}

func (setup calendarSyncSetup) titlesToday() string {
	titles := []string{}
	for _, event := range setup.eventsToday() {
		titles = append(titles, event.Title)
	}
	return strings.Join(titles, ", ")
}

func (setup calendarSyncSetup) eventID(title string) string {
	for _, event := range setup.eventsToday() {
		if event.Title == title {
			return event.EventID
		}
	}
	setup.t.Fatalf("no event %q today", title)
	return ""
}

func (setup calendarSyncSetup) sync() {
	setup.t.Helper()
	accountID := setup.week().CalendarAccounts[0].CalendarAccountID
	if err := setup.scritto.SyncCalendarAccountOnce(context.Background(), accountID); err != nil {
		setup.t.Fatal(err)
	}
}

func (setup calendarSyncSetup) rename(eventID string, title string) {
	setup.t.Helper()
	detail := must[*EventDetail](setup.t)(setup.scritto.ReadEventDetail(eventID))
	changes := EventChanges{CalendarID: detail.CalendarID, Title: title, Day: detail.Day, Starts: detail.Starts, Ends: detail.Ends,
		IsAllDay: detail.IsAllDay, Location: detail.Location, Notes: detail.Notes, AlertMinutesBefore: detail.AlertMinutesBefore}
	if err := setup.scritto.SaveEvent(eventID, changes); err != nil {
		setup.t.Fatal(err)
	}
}

func (setup calendarSyncSetup) perform(action UserAction) {
	setup.t.Helper()
	if _, err := setup.scritto.PerformUserAction(action); err != nil {
		setup.t.Fatal(err)
	}
}

func TestAddingACalendarAccountFindsItsCalendarsAndEvents(t *testing.T) {
	setup := signedInToCalendars(t)
	calendars := []string{}
	for _, calendar := range setup.week().Calendars {
		readOnly := ""
		if calendar.IsReadOnly {
			readOnly = " read-only"
		}
		calendars = append(calendars, calendar.Name+" "+calendar.Colour+readOnly)
	}
	expectEqual(t, strings.Join(calendars, ", "), "Work #16A34A, Holidays #2f6bff read-only")
	expectEqual(t, setup.titlesToday(), "Call with Kiko, Gym")
}

func TestAWrongPasswordAddsNoCalendarAccount(t *testing.T) {
	server := startFakeCalendarServer(t)
	scritto := must[*Scritto](t)(OpenScritto(filepath.Join(t.TempDir(), "profile")))
	scritto.KeepPasswordsInMemory()
	err := scritto.AddCalendarAccount(context.Background(), NewCalendarAccount{Provider: "caldav",
		UserName: fakeCalendarUserName, Password: "wrong", ServerAddress: server.address})
	if err == nil {
		t.Fatal("added with a wrong password")
	}
}

func TestEventChangesInScrittoReachTheServerWithWhatScrittoDoesNotShow(t *testing.T) {
	setup := signedInToCalendars(t)
	setup.rename(setup.eventID("Call with Kiko"), "Call with Kiko, phase 2")
	setup.sync()

	onTheServer, _ := setup.server.eventText(callWithKikoPath)
	expectEqual(t, strings.Contains(onTheServer, `SUMMARY:Call with Kiko\, phase 2`), true)
	expectEqual(t, strings.Contains(onTheServer, "ATTENDEE;CN=Anna:mailto:anna@kiko.example"), true)
	setup.sync()
	expectEqual(t, setup.titlesToday(), "Call with Kiko, phase 2, Gym")
}

func TestEventsAddedInScrittoAreSavedOnTheServer(t *testing.T) {
	setup := signedInToCalendars(t)
	must[string](t)(setup.scritto.AddEvent(NewEvent{Title: "Lunch with Marco", Day: setup.today, Starts: "12:30"}))
	setup.sync()

	newPaths := []string{}
	for _, path := range setup.server.eventPaths() {
		if strings.HasSuffix(path, "scritto.app.ics") {
			newPaths = append(newPaths, path)
		}
	}
	expectEqual(t, len(newPaths), 1)
	expectEqual(t, strings.HasPrefix(newPaths[0], "/calendars/me/work/"), true)
	text, _ := setup.server.eventText(newPaths[0])
	expectEqual(t, strings.Contains(text, "SUMMARY:Lunch with Marco"), true)
	setup.sync()
	expectEqual(t, strings.Count(setup.titlesToday(), "Lunch with Marco"), 1)
}

func TestEventChangesAndRemovalsOnTheServerReachScritto(t *testing.T) {
	setup := signedInToCalendars(t)
	setup.server.putEvent(callWithKikoPath, callWithKiko(setup.today, "Call with Kiko, moved"))
	setup.server.removeEvent("/calendars/me/work/gym.ics")
	setup.sync()
	expectEqual(t, setup.titlesToday(), "Call with Kiko, moved")
}

func TestWhenBothSidesChangedAnEventTheServerWins(t *testing.T) {
	setup := signedInToCalendars(t)
	setup.rename(setup.eventID("Call with Kiko"), "Renamed in Scritto")
	setup.server.putEvent(callWithKikoPath, callWithKiko(setup.today, "Renamed on the phone"))
	setup.sync()
	expectEqual(t, setup.titlesToday(), "Renamed on the phone, Gym")
	onTheServer, _ := setup.server.eventText(callWithKikoPath)
	expectEqual(t, strings.Contains(onTheServer, "Renamed on the phone"), true)
}

func TestADeletedEventStaysOnTheServerWhileItCanBeUndone(t *testing.T) {
	setup := signedInToCalendars(t)
	setup.perform(UserAction{Type: "deleteEvent", EventID: setup.eventID("Call with Kiko")})
	setup.sync()
	expectEqual(t, setup.titlesToday(), "Gym")
	_, isOnTheServer := setup.server.eventText(callWithKikoPath)
	expectEqual(t, isOnTheServer, true)

	setup.perform(UserAction{Type: "undoLastAction"})
	expectEqual(t, setup.titlesToday(), "Call with Kiko, Gym")
}

func TestTheCalendarHomeIsLookedForOnlyOnce(t *testing.T) {
	setup := signedInToCalendars(t)
	setup.sync()
	requestsBefore := len(setup.server.requestsSoFar())
	setup.sync()
	requests := setup.server.requestsSoFar()[requestsBefore:]
	expectEqual(t, strings.Join(requests, ", "), "PROPFIND /calendars/me/")
}

func TestAnEventTheServerRefusesKeepsWhyAndTheOthersStillGo(t *testing.T) {
	setup := signedInToCalendars(t)
	setup.server.refuseChangesTo(callWithKikoPath)
	call := setup.eventID("Call with Kiko")
	setup.rename(call, "Call with Kiko, phase 2")
	must[string](t)(setup.scritto.AddEvent(NewEvent{Title: "Lunch with Marco", Day: setup.today, Starts: "12:30"}))
	setup.sync()

	detail := must[*EventDetail](t)(setup.scritto.ReadEventDetail(call))
	expectEqual(t, detail.UploadProblem, "The calendar server refused it: 403 Forbidden")
	expectEqual(t, strings.Count(strings.Join(setup.server.eventPaths(), " "), "scritto.app.ics"), 1)
}
