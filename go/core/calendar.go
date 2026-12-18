package core

// Calendars and their events as the Calendar page, Today and the event panel
// show them. Events of calendars on a server are changed here first and
// marked for upload; the calendar sync sends them.

import (
	"cmp"
	"database/sql"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

type CalendarView struct {
	// Kind is "week" or "month".
	Kind string `json:"kind"`
	// Day is any day in the week or month, as 2026-12-03.
	Day string `json:"day"`
}

type CalendarScreen struct {
	// Title is "30 Nov – 6 Dec 2026" or "December 2026".
	Title            string               `json:"title"`
	PreviousDay      string               `json:"previousDay"`
	NextDay          string               `json:"nextDay"`
	Today            string               `json:"today"`
	Days             []CalendarDay        `json:"days"`
	Calendars        []CalendarChoice     `json:"calendars"`
	CalendarAccounts []CalendarAccountRow `json:"calendarAccounts"`
	// CalendarOffers are mail accounts whose calendar could come in too.
	CalendarOffers []CalendarOffer `json:"calendarOffers"`
	// ShowsTodos and ShowsReminders are what the View menu switches on.
	ShowsTodos     bool `json:"showsTodos"`
	ShowsReminders bool `json:"showsReminders"`
}

type CalendarDay struct {
	Day string `json:"day"`
	// WeekdayLabel is "Thu", NumberLabel "3".
	WeekdayLabel string `json:"weekdayLabel"`
	NumberLabel  string `json:"numberLabel"`
	IsToday      bool   `json:"isToday"`
	IsPast       bool   `json:"isPast"`
	// IsInMonth is false for the days of the next or previous month in the month view.
	IsInMonth    bool          `json:"isInMonth"`
	AllDayEvents []ShownEvent  `json:"allDayEvents"`
	TimedEvents  []ShownEvent  `json:"timedEvents"`
	Todos        []DayTodo     `json:"todos"`
	Reminders    []DayReminder `json:"reminders"`
	// FoundInMail are timed meetings emails invite to, not in a calendar yet.
	FoundInMail []FoundMeeting `json:"foundInMail"`
	// NowMinute is minutes since midnight now, on today only: where the red line goes.
	NowMinute *int `json:"nowMinute"`
}

type ShownEvent struct {
	EventID string `json:"eventId"`
	Title   string `json:"title"`
	// TimeLabel is "15:00–15:45".
	TimeLabel string `json:"timeLabel"`
	Location  string `json:"location"`
	Colour    string `json:"colour"`
	// TopMinute and BottomMinute are minutes since midnight where the block starts and ends.
	TopMinute    int `json:"topMinute"`
	BottomMinute int `json:"bottomMinute"`
	// Overlapping events sit side by side: this one's column, of LaneCount.
	Lane        int  `json:"lane"`
	LaneCount   int  `json:"laneCount"`
	IsFromEmail bool `json:"isFromEmail"`
	Repeats     bool `json:"repeats"`
	// JoinAddress is the video call's address, found in its place or notes.
	JoinAddress *string `json:"joinAddress"`
	// IsStarting: starts within 15 minutes or is on now, the time to show Join.
	IsStarting bool `json:"isStarting"`
}

// FoundMeeting is a meeting an email invites to, not in a calendar yet: Add
// puts it there, Ignore hides it.
type FoundMeeting struct {
	InvitationID string `json:"invitationId"`
	Title        string `json:"title"`
	TimeLabel    string `json:"timeLabel"`
	Location     string `json:"location"`
	SenderName   string `json:"senderName"`
	TopMinute    int    `json:"topMinute"`
	BottomMinute int    `json:"bottomMinute"`
}

type DayTodo struct {
	TodoID string `json:"todoId"`
	Title  string `json:"title"`
	Colour string `json:"colour"`
}

type DayReminder struct {
	TodoID         string  `json:"todoId"`
	Title          string  `json:"title"`
	TimeLabel      string  `json:"timeLabel"`
	Minute         int     `json:"minute"`
	ConversationID *string `json:"conversationId"`
}

type CalendarChoice struct {
	CalendarID string `json:"calendarId"`
	Name       string `json:"name"`
	// Detail is the account it comes from, or "On this computer".
	Detail           string `json:"detail"`
	Colour           string `json:"colour"`
	IsShown          bool   `json:"isShown"`
	IsReadOnly       bool   `json:"isReadOnly"`
	IsOnThisComputer bool   `json:"isOnThisComputer"`
}

type CalendarAccountRow struct {
	CalendarAccountID string  `json:"calendarAccountId"`
	UserName          string  `json:"userName"`
	SyncProblem       *string `json:"syncProblem"`
}

type ComingUpEvent struct {
	// EventID is empty for an invitation found in mail.
	EventID string `json:"eventId"`
	// InvitationID is an invitation found in mail, which + Add puts in the calendar.
	InvitationID *string `json:"invitationId"`
	// TimeLabel is "15:00" or "All day".
	TimeLabel string `json:"timeLabel"`
	// DayHeading is "Today", "Tomorrow", "Saturday 5 December".
	DayHeading string `json:"dayHeading"`
	Title      string `json:"title"`
	Detail     string `json:"detail"`
	Colour     string `json:"colour"`
	// JoinAddress joins its online meeting; MeetingService is "Zoom", "Microsoft Teams" and so on.
	JoinAddress    *string `json:"joinAddress"`
	MeetingService string  `json:"meetingService"`
	IsStarting     bool    `json:"isStarting"`
}

// occurrence is one time an event happens: the event's row with this time's start and end.
type occurrence struct {
	eventID            string
	title              string
	location           string
	colour             string
	startsAt           int64
	endsAt             int64
	isAllDay           bool
	repeats            bool
	isFromEmail        bool
	alertMinutesBefore *int64
	notes              string
}

func readCalendarScreen(runner sqlRunner, view CalendarView, now time.Time) (CalendarScreen, error) {
	today := dateOf(now)
	chosenDay, found := parseDate(view.Day)
	if !found {
		chosenDay = today
	}
	isMonth := view.Kind == "month"
	firstOfMonth := Date{chosenDay.Year, chosenDay.Month, 1}
	var firstDay, lastDay, previousDay, nextDay Date
	var title string
	if isMonth {
		lastOfMonth := Date{chosenDay.Year, chosenDay.Month, lengthOfMonth(firstOfMonth)}
		firstDay = mondayOf(firstOfMonth)
		lastDay = mondayOf(lastOfMonth).addDays(6)
		previousDay = dateOf(firstOfMonth.asTime().AddDate(0, -1, 0))
		nextDay = dateOf(firstOfMonth.asTime().AddDate(0, 1, 0))
		title = firstOfMonth.asTime().Format("January 2006")
	} else {
		monday := mondayOf(chosenDay)
		sunday := monday.addDays(6)
		if monday.Month == sunday.Month {
			title = fmt.Sprintf("%d – %s", monday.Day, sunday.asTime().Format("2 Jan 2006"))
		} else {
			title = fmt.Sprintf("%s – %s", monday.asTime().Format("2 Jan"), sunday.asTime().Format("2 Jan 2006"))
		}
		firstDay, lastDay, previousDay, nextDay = monday, sunday, monday.addDays(-7), monday.addDays(7)
	}

	zone := now.Location()
	from := dayStart(firstDay, zone)
	until := dayStart(lastDay.addDays(1), zone)
	occurrences, err := readOccurrences(runner, from, until, now)
	if err != nil {
		return CalendarScreen{}, err
	}
	showsTodos, err := isSettingOn(runner, "calendar_todos")
	if err != nil {
		return CalendarScreen{}, err
	}
	showsReminders, err := isSettingOn(runner, "calendar_reminders")
	if err != nil {
		return CalendarScreen{}, err
	}
	var openTodos []datedTodo
	if showsTodos {
		if openTodos, err = readDatedTodos(runner); err != nil {
			return CalendarScreen{}, err
		}
	}
	var reminders []openReminder
	if showsReminders {
		if reminders, err = readOpenReminders(runner); err != nil {
			return CalendarScreen{}, err
		}
	}
	invitations, err := readTimedInvitations(runner, from, until)
	if err != nil {
		return CalendarScreen{}, err
	}

	days := []CalendarDay{}
	for day := firstDay; !lastDay.before(day); day = day.addDays(1) {
		start := dayStart(day, zone)
		end := dayStart(day.addDays(1), zone)
		allDayEvents, timedEvents := []ShownEvent{}, []ShownEvent{}
		for _, item := range occurrences {
			if item.isAllDay {
				first := allDayDate(item.startsAt)
				afterLast := allDayDate(item.endsAt)
				if !day.before(first) && (day.before(afterLast) || first == afterLast && first == day) {
					allDayEvents = append(allDayEvents, shownEvent(item, 0, 0, now))
				}
			} else if item.startsAt < end && (item.endsAt > start || item.startsAt >= start) {
				topMinute := int((max(item.startsAt, start) - start) / 60)
				bottomMinute := int((min(item.endsAt, end) - start) / 60)
				timedEvents = append(timedEvents, shownEvent(item, topMinute, max(bottomMinute, topMinute), now))
			}
		}
		putOverlappingEventsSideBySide(timedEvents)
		dayText := day.String()
		calendarDay := CalendarDay{
			Day:          dayText,
			WeekdayLabel: day.asTime().Format("Mon"),
			NumberLabel:  strconv.Itoa(day.Day),
			IsToday:      day == today,
			IsPast:       day.before(today),
			IsInMonth:    !isMonth || day.Month == firstOfMonth.Month,
			AllDayEvents: allDayEvents,
			TimedEvents:  timedEvents,
			Todos:        []DayTodo{},
			Reminders:    []DayReminder{},
			FoundInMail:  []FoundMeeting{},
		}
		for _, todo := range openTodos {
			if todo.dueOn == dayText {
				calendarDay.Todos = append(calendarDay.Todos, todo.todo)
			}
		}
		for _, reminder := range reminders {
			moment := localTime(reminder.remindAt, now)
			if dateOf(moment) == day {
				calendarDay.Reminders = append(calendarDay.Reminders, DayReminder{
					TodoID: reminder.todoID, Title: reminder.title, TimeLabel: moment.Format("15:04"),
					Minute: moment.Hour()*60 + moment.Minute(), ConversationID: reminder.conversationID,
				})
			}
		}
		for _, invitation := range invitations {
			if invitation.startsAt < end && invitation.endsAt > start {
				calendarDay.FoundInMail = append(calendarDay.FoundInMail, FoundMeeting{
					InvitationID: invitation.invitationID,
					Title:        invitation.title,
					TimeLabel:    localTime(invitation.startsAt, now).Format("15:04") + "–" + localTime(invitation.endsAt, now).Format("15:04"),
					Location:     invitation.location,
					SenderName:   invitation.senderName,
					TopMinute:    int((max(invitation.startsAt, start) - start) / 60),
					BottomMinute: int((min(invitation.endsAt, end) - start) / 60),
				})
			}
		}
		if day == today {
			minute := now.Hour()*60 + now.Minute()
			calendarDay.NowMinute = &minute
		}
		days = append(days, calendarDay)
	}

	calendars, err := readCalendarChoices(runner)
	if err != nil {
		return CalendarScreen{}, err
	}
	accounts, err := readCalendarAccounts(runner)
	if err != nil {
		return CalendarScreen{}, err
	}
	offers, err := readCalendarOffers(runner)
	if err != nil {
		return CalendarScreen{}, err
	}
	return CalendarScreen{
		CalendarOffers: offers,
		Title:          title, PreviousDay: previousDay.String(), NextDay: nextDay.String(), Today: today.String(),
		Days: days, Calendars: calendars, CalendarAccounts: accounts, ShowsTodos: showsTodos, ShowsReminders: showsReminders,
	}, nil
}

type timedInvitation struct {
	invitationID, title, location, senderName string
	startsAt, endsAt                          int64
}

func readTimedInvitations(runner sqlRunner, from int64, until int64) ([]timedInvitation, error) {
	findsMeetings, err := isSettingOn(runner, "find_meetings_in_mail")
	if err != nil || !findsMeetings {
		return nil, err
	}
	rows, err := runner.Query(`SELECT invitations.id, invitations.title, invitations.starts_at, invitations.ends_at,
                invitations.location, messages.sender_name
         FROM invitations JOIN messages ON messages.id = invitations.message_id
         WHERE NOT invitations.is_all_day AND invitations.starts_at < ?2 AND invitations.ends_at > ?1
           AND `+notInACalendarYet+` AND `+stillOffered+`
         ORDER BY invitations.starts_at`, from, until)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var invitations []timedInvitation
	for rows.Next() {
		var item timedInvitation
		if err := rows.Scan(&item.invitationID, &item.title, &item.startsAt, &item.endsAt, &item.location, &item.senderName); err != nil {
			return nil, err
		}
		invitations = append(invitations, item)
	}
	return invitations, rows.Err()
}

func mondayOf(day Date) Date {
	return day.addDays(-mondayZeroOffset(day.weekday()))
}

func dayStart(day Date, zone *time.Location) int64 {
	return time.Date(day.Year, day.Month, day.Day, 0, 0, 0, 0, zone).Unix()
}

func shownEvent(item occurrence, topMinute int, bottomMinute int, now time.Time) ShownEvent {
	timeLabel := "All day"
	if !item.isAllDay {
		timeLabel = localTime(item.startsAt, now).Format("15:04") + "–" + localTime(item.endsAt, now).Format("15:04")
	}
	return ShownEvent{
		EventID: item.eventID, Title: item.title, TimeLabel: timeLabel, Location: item.location, Colour: item.colour,
		TopMinute: topMinute, BottomMinute: bottomMinute, Lane: 0, LaneCount: 1,
		IsFromEmail: item.isFromEmail, Repeats: item.repeats,
		JoinAddress: joinAddress(item.location, item.notes),
		IsStarting:  isStarting(item.startsAt, item.endsAt, item.isAllDay, now),
	}
}

// joinAddress is the address that joins the online meeting in the event's place or notes, or nil.
func joinAddress(location string, notes string) *string {
	if address, _ := findMeeting(location, notes); address != "" {
		return &address
	}
	return nil
}

// isStarting: starts within 15 minutes or is on now, the time Join stands out.
func isStarting(startsAt int64, endsAt int64, isAllDay bool, now time.Time) bool {
	return !isAllDay && now.Unix() >= startsAt-15*60 && now.Unix() < endsAt
}

// putOverlappingEventsSideBySide: events that overlap share the day's width,
// each gets the first free column of its group of overlapping events.
func putOverlappingEventsSideBySide(events []ShownEvent) {
	slices.SortStableFunc(events, func(first ShownEvent, second ShownEvent) int {
		if first.TopMinute != second.TopMinute {
			return cmp.Compare(first.TopMinute, second.TopMinute)
		}
		return cmp.Compare(second.BottomMinute, first.BottomMinute)
	})
	groupStart := 0
	groupEndMinute := 0
	var laneEnds []int
	for index := range events {
		eventTop := events[index].TopMinute
		if index > 0 && eventTop >= groupEndMinute {
			for groupIndex := groupStart; groupIndex < index; groupIndex++ {
				events[groupIndex].LaneCount = len(laneEnds)
			}
			groupStart = index
			laneEnds = nil
		}
		bottom := max(events[index].BottomMinute, eventTop+20)
		lane := slices.IndexFunc(laneEnds, func(end int) bool { return end <= eventTop })
		if lane >= 0 {
			laneEnds[lane] = bottom
		} else {
			laneEnds = append(laneEnds, bottom)
			lane = len(laneEnds) - 1
		}
		events[index].Lane = lane
		if index == groupStart {
			groupEndMinute = bottom
		} else {
			groupEndMinute = max(groupEndMinute, bottom)
		}
	}
	for index := groupStart; index < len(events); index++ {
		events[index].LaneCount = max(len(laneEnds), 1)
	}
}

// readOccurrences is every time an event of a shown calendar happens from from to until.
func readOccurrences(runner sqlRunner, from int64, until int64, now time.Time) ([]occurrence, error) {
	rows, err := runner.Query(`SELECT events.id, events.title, events.location, calendars.colour, events.starts_at, events.ends_at,
                events.is_all_day, events.time_zone, events.repeat_rule, events.skipped_starts,
                events.from_message_id IS NOT NULL, events.alert_minutes_before, events.notes
         FROM events JOIN calendars ON calendars.id = events.calendar_id
         WHERE calendars.is_shown AND events.deleted_at IS NULL AND events.starts_at < ?2
           AND (events.ends_at > ?1 OR events.repeat_rule != '' AND coalesce(events.repeats_until, ?1) >= ?1
                OR events.starts_at >= ?1)
         ORDER BY events.starts_at`, from, until)
	if err != nil {
		return nil, err
	}
	type eventRow struct {
		event                               occurrence
		timeZone, repeatRule, skippedStarts string
	}
	var eventRows []eventRow
	for rows.Next() {
		var row eventRow
		var alert sql.NullInt64
		if err := rows.Scan(&row.event.eventID, &row.event.title, &row.event.location, &row.event.colour, &row.event.startsAt,
			&row.event.endsAt, &row.event.isAllDay, &row.timeZone, &row.repeatRule, &row.skippedStarts,
			&row.event.isFromEmail, &alert, &row.event.notes); err != nil {
			rows.Close()
			return nil, err
		}
		row.event.alertMinutesBefore = optionalInt(alert)
		eventRows = append(eventRows, row)
	}
	rows.Close()

	occurrences := []occurrence{}
	for _, row := range eventRows {
		if row.repeatRule == "" {
			occurrences = append(occurrences, row.event)
			continue
		}
		zone, err := time.LoadLocation(row.timeZone)
		if err != nil || row.timeZone == "" {
			zone = now.Location()
		}
		var skippedStarts []int64
		for _, start := range strings.Fields(row.skippedStarts) {
			if seconds, err := strconv.ParseInt(start, 10, 64); err == nil {
				skippedStarts = append(skippedStarts, seconds)
			}
		}
		length := row.event.endsAt - row.event.startsAt
		repeating := repeatingEvent{
			startsAt: row.event.startsAt, isAllDay: row.event.isAllDay, timeZone: zone,
			repeatRule: row.repeatRule, skippedStarts: skippedStarts,
		}
		for _, start := range startsBetween(repeating, from-max(length, 0), until) {
			repeated := row.event
			repeated.startsAt = start
			repeated.endsAt = start + length
			repeated.repeats = true
			occurrences = append(occurrences, repeated)
		}
	}
	slices.SortStableFunc(occurrences, func(first occurrence, second occurrence) int {
		return cmp.Compare(first.startsAt, second.startsAt)
	})
	return occurrences, nil
}

func optionalInt(value sql.NullInt64) *int64 {
	if !value.Valid {
		return nil
	}
	return &value.Int64
}

func optionalString(value sql.NullString) *string {
	if !value.Valid {
		return nil
	}
	return &value.String
}

type datedTodo struct {
	dueOn string
	todo  DayTodo
}

func readDatedTodos(runner sqlRunner) ([]datedTodo, error) {
	rows, err := runner.Query(`SELECT todos.due_on, todos.id, todos.title, coalesce(todo_lists.colour, '#9aa0aa')
         FROM todos LEFT JOIN todo_lists ON todo_lists.id = todos.list_id
         WHERE todos.due_on IS NOT NULL AND todos.remind_at IS NULL AND todos.done_at IS NULL
           AND todos.deleted_at IS NULL
         ORDER BY todos.created_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var todos []datedTodo
	for rows.Next() {
		var item datedTodo
		if err := rows.Scan(&item.dueOn, &item.todo.TodoID, &item.todo.Title, &item.todo.Colour); err != nil {
			return nil, err
		}
		todos = append(todos, item)
	}
	return todos, rows.Err()
}

type openReminder struct {
	remindAt       int64
	todoID, title  string
	conversationID *string
}

// readOpenReminders are open to-dos with a time, with the conversation they came from.
func readOpenReminders(runner sqlRunner) ([]openReminder, error) {
	rows, err := runner.Query(`SELECT todos.remind_at, todos.id, todos.title, messages.conversation_id
         FROM todos LEFT JOIN messages ON messages.id = todos.from_message_id
         WHERE todos.remind_at IS NOT NULL AND todos.done_at IS NULL AND todos.deleted_at IS NULL
         ORDER BY todos.remind_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var reminders []openReminder
	for rows.Next() {
		var item openReminder
		var conversationID sql.NullString
		if err := rows.Scan(&item.remindAt, &item.todoID, &item.title, &conversationID); err != nil {
			return nil, err
		}
		item.conversationID = optionalString(conversationID)
		reminders = append(reminders, item)
	}
	return reminders, rows.Err()
}

func readCalendarChoices(runner sqlRunner) ([]CalendarChoice, error) {
	rows, err := runner.Query(`SELECT calendars.id, calendars.name, coalesce(calendar_accounts.user_name, ''), calendars.colour,
                calendars.is_shown, calendars.is_read_only, calendars.calendar_account_id IS NULL
         FROM calendars LEFT JOIN calendar_accounts ON calendar_accounts.id = calendars.calendar_account_id
         ORDER BY calendars.is_read_only, calendars.created_at, calendars.name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	calendars := []CalendarChoice{}
	for rows.Next() {
		var choice CalendarChoice
		var account string
		if err := rows.Scan(&choice.CalendarID, &choice.Name, &account, &choice.Colour, &choice.IsShown,
			&choice.IsReadOnly, &choice.IsOnThisComputer); err != nil {
			return nil, err
		}
		choice.Detail = account
		if choice.IsOnThisComputer {
			choice.Detail = "On this computer"
		}
		calendars = append(calendars, choice)
	}
	return calendars, rows.Err()
}

type CalendarOffer struct {
	AccountID    string `json:"accountId"`
	EmailAddress string `json:"emailAddress"`
	// Provider is "gmail" or "icloud".
	Provider string `json:"provider"`
}

// readCalendarOffers are Gmail and iCloud accounts whose calendar isn't in Scritto, unless the person said no.
func readCalendarOffers(runner sqlRunner) ([]CalendarOffer, error) {
	rows, err := runner.Query(`SELECT id, email_address, provider FROM accounts
         WHERE archived_at IS NULL AND provider IN ('gmail', 'icloud')
           AND NOT EXISTS (SELECT 1 FROM settings WHERE settings.name = 'no_calendar_offer_' || accounts.id)
           AND NOT EXISTS (SELECT 1 FROM calendar_accounts WHERE
                 (calendar_accounts.provider = 'google' AND accounts.provider = 'gmail' AND calendar_accounts.user_name = accounts.email_address COLLATE NOCASE)
              OR (calendar_accounts.provider = 'icloud' AND accounts.provider = 'icloud'
                  AND calendar_accounts.user_name IN (accounts.sign_in_name, accounts.email_address) COLLATE NOCASE))
         ORDER BY created_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	offers := []CalendarOffer{}
	for rows.Next() {
		var offer CalendarOffer
		if err := rows.Scan(&offer.AccountID, &offer.EmailAddress, &offer.Provider); err != nil {
			return nil, err
		}
		offers = append(offers, offer)
	}
	return offers, rows.Err()
}

func readCalendarAccounts(runner sqlRunner) ([]CalendarAccountRow, error) {
	rows, err := runner.Query("SELECT id, user_name, sync_problem FROM calendar_accounts ORDER BY created_at")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	accounts := []CalendarAccountRow{}
	for rows.Next() {
		var account CalendarAccountRow
		var problem sql.NullString
		if err := rows.Scan(&account.CalendarAccountID, &account.UserName, &problem); err != nil {
			return nil, err
		}
		account.SyncProblem = optionalString(problem)
		accounts = append(accounts, account)
	}
	return accounts, rows.Err()
}

// invitationColour: drawn dotted until + Add puts the event in a calendar.
const invitationColour = "#2f6bff"

// readComingUp is the next few events from now on, for Today, with the
// invitations found in mail that no calendar has yet.
func readComingUp(runner sqlRunner, now time.Time, most int) ([]ComingUpEvent, error) {
	nowSeconds := now.Unix()
	todayStart := dayStart(dateOf(now), now.Location())
	until := nowSeconds + 14*86_400
	hasNotEnded := func(startsAt int64, endsAt int64, isAllDay bool) bool {
		if isAllDay {
			return dateOf(now).before(allDayDate(endsAt))
		}
		return endsAt > nowSeconds || startsAt >= nowSeconds
	}
	type startAndRow struct {
		startsAt int64
		row      ComingUpEvent
	}
	var comingUp []startAndRow
	occurrences, err := readOccurrences(runner, todayStart, until, now)
	if err != nil {
		return nil, err
	}
	for _, item := range occurrences {
		if !hasNotEnded(item.startsAt, item.endsAt, item.isAllDay) {
			continue
		}
		details := []string{item.location}
		if item.isFromEmail {
			details = append(details, "from an email")
		}
		row := comingUpRow(item.title, item.startsAt, item.isAllDay, details, item.colour, now)
		row.EventID = item.eventID
		if address, service := findMeeting(item.location, item.notes); address != "" {
			row.JoinAddress, row.MeetingService = &address, service
		}
		row.IsStarting = isStarting(item.startsAt, item.endsAt, item.isAllDay, now)
		comingUp = append(comingUp, startAndRow{item.startsAt, row})
	}

	findsMeetings, err := isSettingOn(runner, "find_meetings_in_mail")
	if err != nil {
		return nil, err
	}
	rows, err := runner.Query(`SELECT invitations.id, invitations.title, invitations.starts_at, invitations.ends_at, invitations.is_all_day,
                invitations.location, messages.sender_name
         FROM invitations JOIN messages ON messages.id = invitations.message_id
         WHERE ?3 AND invitations.starts_at < ?2 AND invitations.ends_at >= ?1 AND `+notInACalendarYet+` AND `+stillOffered+`
         ORDER BY invitations.starts_at`, todayStart, until, findsMeetings)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var invitationID, title, location, senderName string
		var startsAt, endsAt int64
		var isAllDay bool
		if err := rows.Scan(&invitationID, &title, &startsAt, &endsAt, &isAllDay, &location, &senderName); err != nil {
			rows.Close()
			return nil, err
		}
		if !hasNotEnded(startsAt, endsAt, isAllDay) {
			continue
		}
		row := comingUpRow(title, startsAt, isAllDay, []string{location, "Found in an email from " + senderName}, invitationColour, now)
		row.InvitationID = &invitationID
		comingUp = append(comingUp, startAndRow{startsAt, row})
	}
	rows.Close()

	slices.SortStableFunc(comingUp, func(first startAndRow, second startAndRow) int {
		return cmp.Compare(first.startsAt, second.startsAt)
	})
	result := []ComingUpEvent{}
	for index := 0; index < len(comingUp) && index < most; index++ {
		result = append(result, comingUp[index].row)
	}
	return result, nil
}

func comingUpRow(title string, startsAt int64, isAllDay bool, details []string, colour string, now time.Time) ComingUpEvent {
	day := dateOf(localTime(startsAt, now))
	timeLabel := localTime(startsAt, now).Format("15:04")
	if isAllDay {
		day = allDayDate(startsAt)
		if day.before(dateOf(now)) {
			day = dateOf(now)
		}
		timeLabel = "All day"
	}
	var shownDetails []string
	for _, detail := range details {
		if detail != "" {
			shownDetails = append(shownDetails, detail)
		}
	}
	return ComingUpEvent{
		TimeLabel: timeLabel, DayHeading: dayHeading(day, dateOf(now)), Title: title,
		Detail: strings.Join(shownDetails, " · "), Colour: colour,
	}
}

// addCalendarOnThisComputer returns the new calendar's id.
func addCalendarOnThisComputer(runner sqlRunner, name string, colour string) (string, error) {
	if colour == "" {
		var err error
		if colour, err = unusedColour(runner, "calendars"); err != nil {
			return "", err
		}
	}
	calendarID := newUlid()
	_, err := runner.Exec("INSERT INTO calendars (id, name, colour, created_at) VALUES (?1, ?2, ?3, unixepoch())",
		calendarID, strings.TrimSpace(name), colour)
	return calendarID, err
}

func showCalendar(runner sqlRunner, calendarID string, isShown bool) error {
	_, err := runner.Exec("UPDATE calendars SET is_shown = ?2 WHERE id = ?1", calendarID, isShown)
	return err
}

// removeCalendarOnThisComputer: only calendars on this computer are removed; the others go with their account.
func removeCalendarOnThisComputer(runner sqlRunner, calendarID string) error {
	_, err := runner.Exec("DELETE FROM calendars WHERE id = ?1 AND calendar_account_id IS NULL", calendarID)
	return err
}

func removeCalendarAccount(runner sqlRunner, calendarAccountID string) error {
	_, err := runner.Exec("DELETE FROM calendar_accounts WHERE id = ?1", calendarAccountID)
	return err
}
