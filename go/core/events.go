package core

// One event: reading it for the event panel, adding, Block time and saving.
// Times are typed as local "15:00" on a day; all-day events keep midnight UTC.

import (
	"database/sql"
	"fmt"
	"strings"
	"time"
)

// EventDetail is an event as the event panel shows and edits it.
type EventDetail struct {
	EventID      string `json:"eventId"`
	CalendarID   string `json:"calendarId"`
	CalendarName string `json:"calendarName"`
	Colour       string `json:"colour"`
	Title        string `json:"title"`
	Day          string `json:"day"`
	DayLabel     string `json:"dayLabel"`
	// Starts and Ends are "15:00".
	Starts             string `json:"starts"`
	Ends               string `json:"ends"`
	IsAllDay           bool   `json:"isAllDay"`
	Location           string `json:"location"`
	Notes              string `json:"notes"`
	AlertMinutesBefore *int64 `json:"alertMinutesBefore"`
	RepeatLabel        string `json:"repeatLabel"`
	// CanBeChanged: read-only calendars and repeating events are changed in the app they come from.
	CanBeChanged bool `json:"canBeChanged"`
	// UploadProblem is why the calendar server refused the last change, or empty.
	UploadProblem string           `json:"uploadProblem"`
	SourceEmail   *SourceEmail     `json:"sourceEmail"`
	Todo          *EventTodo       `json:"todo"`
	Calendars     []CalendarChoice `json:"calendars"`
	// JoinAddress joins its online meeting; MeetingService is "Zoom", "Microsoft Teams" and so on.
	JoinAddress    *string    `json:"joinAddress"`
	MeetingService string     `json:"meetingService"`
	TidyNotes      []NotePart `json:"tidyNotes"`
}

type EventTodo struct {
	TodoID string `json:"todoId"`
	Title  string `json:"title"`
	IsDone bool   `json:"isDone"`
}

type EventChanges struct {
	CalendarID         string `json:"calendarId"`
	Title              string `json:"title"`
	Day                string `json:"day"`
	Starts             string `json:"starts"`
	Ends               string `json:"ends"`
	IsAllDay           bool   `json:"isAllDay"`
	Location           string `json:"location"`
	Notes              string `json:"notes"`
	AlertMinutesBefore *int64 `json:"alertMinutesBefore"`
}

type NewEvent struct {
	Title string `json:"title"`
	Day   string `json:"day"`
	// Starts is "15:00", or empty for an all-day event.
	Starts string `json:"starts"`
	// Ends is "16:15", "24:00" for midnight, or empty for an hour after Starts.
	Ends          string  `json:"ends"`
	FromMessageID *string `json:"fromMessageId"`
}

func readEventDetail(runner sqlRunner, eventID string, now time.Time) (*EventDetail, error) {
	detail := EventDetail{EventID: eventID}
	var startsAt, endsAt int64
	var alert sql.NullInt64
	var repeatRule string
	var isChangedRepeat, isReadOnly bool
	var fromMessageID, todoID sql.NullString
	var icalText string
	found, err := queryOptional(runner, `SELECT events.calendar_id, calendars.name, calendars.colour, events.title, events.starts_at,
                    events.ends_at, events.is_all_day, events.location, events.notes, events.alert_minutes_before,
                    events.repeat_rule, events.is_changed_repeat, calendars.is_read_only, events.from_message_id,
                    events.todo_id, events.upload_problem, events.ical_text
             FROM events JOIN calendars ON calendars.id = events.calendar_id
             WHERE events.id = ?1 AND events.deleted_at IS NULL`, []any{eventID},
		&detail.CalendarID, &detail.CalendarName, &detail.Colour, &detail.Title, &startsAt, &endsAt, &detail.IsAllDay,
		&detail.Location, &detail.Notes, &alert, &repeatRule, &isChangedRepeat, &isReadOnly, &fromMessageID, &todoID, &detail.UploadProblem, &icalText)
	if err != nil || !found {
		return nil, err
	}
	day := dateOf(localTime(startsAt, now))
	if detail.IsAllDay {
		day = allDayDate(startsAt)
	}
	detail.Day = day.String()
	detail.DayLabel = dayLabel(day, dateOf(now))
	detail.Starts = localTime(startsAt, now).Format("15:04")
	detail.Ends = localTime(endsAt, now).Format("15:04")
	detail.AlertMinutesBefore = optionalInt(alert)
	detail.RepeatLabel = repeatLabel(repeatRule)
	if isChangedRepeat {
		detail.RepeatLabel = "Changed on this day only"
	}
	if address, service := findMeeting(detail.Location, detail.Notes, icalText); address != "" {
		detail.JoinAddress, detail.MeetingService = &address, service
	}
	detail.TidyNotes = TidyEventNotes(detail.Notes)
	detail.CanBeChanged = !isReadOnly && repeatRule == "" && !isChangedRepeat
	if fromMessageID.Valid {
		if detail.SourceEmail, err = readSourceEmail(runner, fromMessageID.String, now); err != nil {
			return nil, err
		}
	}
	if todoID.Valid {
		todo := EventTodo{TodoID: todoID.String}
		found, err := queryOptional(runner, "SELECT title, done_at IS NOT NULL FROM todos WHERE id = ?1 AND deleted_at IS NULL",
			[]any{todoID.String}, &todo.Title, &todo.IsDone)
		if err != nil {
			return nil, err
		}
		if found {
			detail.Todo = &todo
		}
	}
	calendars, err := readCalendarChoices(runner)
	if err != nil {
		return nil, err
	}
	detail.Calendars = []CalendarChoice{}
	for _, calendar := range calendars {
		if !calendar.IsReadOnly {
			detail.Calendars = append(detail.Calendars, calendar)
		}
	}
	return &detail, nil
}

// addEvent adds an event to the first calendar that can take one (made on
// this computer when there is none yet) and returns its id.
func addEvent(runner sqlRunner, newEvent NewEvent, now time.Time) (string, error) {
	day, found := parseDate(newEvent.Day)
	if !found {
		return "", fmt.Errorf("%s isn't a day.", newEvent.Day)
	}
	isAllDay := newEvent.Starts == ""
	var startsAt, endsAt int64
	if isAllDay {
		startsAt, endsAt = allDaySeconds(day), allDaySeconds(day.addDays(1))
	} else {
		var err error
		if startsAt, err = localMoment(day, newEvent.Starts, now); err != nil {
			return "", err
		}
		endsAt = startsAt + 3_600
		if newEvent.Ends == "24:00" {
			endsAt, err = localMoment(day.addDays(1), "00:00", now)
		} else if newEvent.Ends != "" {
			endsAt, err = localMoment(day, newEvent.Ends, now)
		}
		if err != nil {
			return "", err
		}
		if endsAt <= startsAt {
			return "", fmt.Errorf("An event has to end after it starts.")
		}
	}
	calendarID, err := calendarForNewEvents(runner)
	if err != nil {
		return "", err
	}
	return insertEvent(runner, calendarID, newEvent.Title, startsAt, endsAt, isAllDay, newEvent.FromMessageID, nil)
}

// blockTimeForTodo puts an hour for the to-do in the calendar: on its day at
// 9:00, or today at the next full hour.
func blockTimeForTodo(runner sqlRunner, todoID string, now time.Time) (string, error) {
	var title string
	var dueOn sql.NullString
	if err := runner.QueryRow("SELECT title, due_on FROM todos WHERE id = ?1", todoID).Scan(&title, &dueOn); err != nil {
		return "", err
	}
	day, found := parseDate(dueOn.String)
	if !found {
		day = dateOf(now)
	}
	hour := 9
	if day == dateOf(now) {
		hour = min(now.Hour()+1, 23)
	}
	start, err := localMoment(day, fmt.Sprintf("%02d:00", hour), now)
	if err != nil {
		return "", err
	}
	calendarID, err := calendarForNewEvents(runner)
	if err != nil {
		return "", err
	}
	return insertEvent(runner, calendarID, title, start, start+3_600, false, nil, &todoID)
}

func insertEvent(runner sqlRunner, calendarID string, title string, startsAt int64, endsAt int64, isAllDay bool,
	fromMessageID *string, todoID *string) (string, error) {
	eventID := newUlid()
	_, err := runner.Exec(`INSERT INTO events (id, calendar_id, uid, title, starts_at, ends_at, is_all_day, from_message_id, todo_id,
                             needs_upload, updated_at)
         VALUES (?1, ?2, ?3, ?4, ?5, ?6, ?7, ?8, ?9,
                 (SELECT calendar_account_id IS NOT NULL FROM calendars WHERE id = ?2), unixepoch())`,
		eventID, calendarID, strings.ToLower(eventID)+"@scritto.app", strings.TrimSpace(title), startsAt, endsAt, isAllDay,
		fromMessageID, todoID)
	return eventID, err
}

func insertEventFromInvitation(runner sqlRunner, invitation eventFromInvitation) (string, error) {
	// An event already there with the same UID is the one this invitation is: no second copy.
	var eventID string
	found, err := queryOptional(runner, "SELECT id FROM events WHERE (uid = ?1 OR from_message_id = ?2) AND deleted_at IS NULL",
		[]any{invitation.uid, invitation.messageID}, &eventID)
	if err != nil || found {
		return eventID, err
	}
	calendarID, err := calendarOfTheAccountThatGot(runner, invitation.messageID)
	if err != nil {
		return "", err
	}
	eventID = newUlid()
	_, err = runner.Exec(`INSERT INTO events (id, calendar_id, uid, title, starts_at, ends_at, is_all_day, location, from_message_id,
                             needs_upload, updated_at)
         VALUES (?1, ?2, ?3, ?4, ?5, ?6, ?7, ?8, ?9,
                 (SELECT calendar_account_id IS NOT NULL FROM calendars WHERE id = ?2), unixepoch())`,
		eventID, calendarID, invitation.uid, invitation.title, invitation.startsAt, invitation.endsAt, invitation.isAllDay,
		invitation.location, invitation.messageID)
	return eventID, err
}

// calendarOfTheAccountThatGot is the calendar of the mail account the email came to, as its calendar is named
// after the address; without one, the calendar new events go to.
func calendarOfTheAccountThatGot(runner sqlRunner, messageID string) (string, error) {
	var calendarID string
	found, err := queryOptional(runner, `SELECT calendars.id FROM calendars
         JOIN accounts ON lower(accounts.email_address) = lower(calendars.name)
         JOIN messages ON messages.account_id = accounts.id
         WHERE messages.id = ?1 AND NOT calendars.is_read_only AND calendars.calendar_account_id IS NOT NULL
         ORDER BY calendars.created_at LIMIT 1`, []any{messageID}, &calendarID)
	if err != nil || found {
		return calendarID, err
	}
	return calendarForNewEvents(runner)
}

// calendarForNewEvents is the first calendar that can be changed, one kept on a server before one on this computer.
func calendarForNewEvents(runner sqlRunner) (string, error) {
	var calendarID string
	found, err := queryOptional(runner, "SELECT id FROM calendars WHERE NOT is_read_only ORDER BY calendar_account_id IS NULL, created_at LIMIT 1", nil, &calendarID)
	if err != nil || found {
		return calendarID, err
	}
	return addCalendarOnThisComputer(runner, "Calendar", "")
}

// saveEvent: starts and ends are local times; an end before the start is on the next day.
func saveEvent(runner sqlRunner, eventID string, changes EventChanges, now time.Time) error {
	var oldCalendarID string
	var oldLength int64
	if err := runner.QueryRow("SELECT calendar_id, ends_at - starts_at FROM events WHERE id = ?1", eventID).
		Scan(&oldCalendarID, &oldLength); err != nil {
		return err
	}
	day, found := parseDate(changes.Day)
	if !found {
		return fmt.Errorf("%s isn't a day.", changes.Day)
	}
	var startsAt, endsAt int64
	if changes.IsAllDay {
		startsAt = allDaySeconds(day)
		endsAt = startsAt + max(oldLength/86_400, 1)*86_400
	} else {
		var err error
		if startsAt, err = localMoment(day, changes.Starts, now); err != nil {
			return err
		}
		if endsAt, err = localMoment(day, changes.Ends, now); err != nil {
			return err
		}
		if endsAt <= startsAt {
			endsAt += 86_400
		}
	}
	if changes.CalendarID != oldCalendarID {
		if err := leaveADeletionForTheOldCalendar(runner, eventID); err != nil {
			return err
		}
	}
	_, err := runner.Exec(`UPDATE events SET calendar_id = ?2, title = ?3, starts_at = ?4, ends_at = ?5, is_all_day = ?6,
                           time_zone = '', location = ?7, notes = ?8, alert_minutes_before = ?9,
                           needs_upload = (SELECT calendar_account_id IS NOT NULL FROM calendars WHERE id = ?2),
                           upload_problem = '', updated_at = unixepoch()
         WHERE id = ?1`,
		eventID, changes.CalendarID, strings.TrimSpace(changes.Title), startsAt, endsAt, changes.IsAllDay,
		strings.TrimSpace(changes.Location), changes.Notes, changes.AlertMinutesBefore)
	return err
}

// leaveADeletionForTheOldCalendar: an event moved to another calendar is
// removed from the server it was on, and added to the new calendar's as a new event.
func leaveADeletionForTheOldCalendar(runner sqlRunner, eventID string) error {
	if _, err := runner.Exec(`INSERT INTO events (id, calendar_id, uid, title, starts_at, ends_at, remote_address, remote_etag,
                             needs_upload, deleted_at, updated_at)
         SELECT ?2, calendar_id, uid, title, starts_at, ends_at, remote_address, remote_etag, 1, 0, unixepoch()
         FROM events WHERE id = ?1 AND remote_address IS NOT NULL`, eventID, newUlid()); err != nil {
		return err
	}
	_, err := runner.Exec("UPDATE events SET remote_address = NULL, remote_etag = NULL, ical_text = '' WHERE id = ?1", eventID)
	return err
}

func localMoment(day Date, timeText string, now time.Time) (int64, error) {
	moment, err := time.Parse("15:04", timeText)
	if err != nil {
		return 0, fmt.Errorf("%s isn't a time like 15:30.", timeText)
	}
	return time.Date(day.Year, day.Month, day.Day, moment.Hour(), moment.Minute(), 0, 0, now.Location()).Unix(), nil
}
