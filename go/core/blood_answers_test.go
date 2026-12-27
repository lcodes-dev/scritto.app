package core

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"
	"time"

	"scritto/bloodanswers"
	"scritto/mailmessage"
)

// What the calendar, to-dos, notes and connections answer to made-up input, for the tests of the Blood port.

func pick[Value any](random *rand.Rand, from ...Value) Value { return from[random.IntN(len(from))] }

// answersIn collects the answers of one file.
type answersIn struct {
	random *rand.Rand
	cases  []bloodanswers.Case
}

func newAnswers(seed uint64) *answersIn { return &answersIn{random: rand.New(rand.NewPCG(seed, seed))} }

func (answers *answersIn) add(ask []string, answer ...any) {
	var texts []string
	for _, value := range answer {
		texts = append(texts, fmt.Sprint(value))
	}
	answers.cases = append(answers.cases, bloodanswers.Case{Ask: ask, Answer: texts})
}

// moment is a time within a few years of 3 December 2026.
func (answers *answersIn) moment() int64 {
	return 1796256900 + answers.random.Int64N(8*365*86_400) - 4*365*86_400
}

func (answers *answersIn) zone(t *testing.T) *time.Location {
	return must[*time.Location](t)(time.LoadLocation(pick(answers.random, "UTC", "Europe/Rome", "America/New_York", "Asia/Kolkata", "Australia/Lord_Howe")))
}

func TestBloodAnswersDates(t *testing.T) {
	answers := newAnswers(1)
	for range 500 {
		zone := answers.zone(t)
		now := time.Unix(answers.moment(), 0).In(zone)
		moment := now.Unix() + answers.random.Int64N(20*86_400) - 10*86_400
		if answers.random.IntN(3) == 0 {
			moment = answers.moment()
		}
		day, clock := dateOf(localTime(moment, now)), ClockTime{answers.random.IntN(24), answers.random.IntN(60)}
		answers.add([]string{zone.String(), fmt.Sprint(now.Unix()), fmt.Sprint(moment), clock.String()},
			shortTimeLabel(moment, now), fullTimeLabel(moment, now), daySectionLabel(moment, now), longDateLabel(now),
			laterLabel(time.Unix(moment, 0), now), dayLabel(day, dateOf(now)), dayHeading(day, dateOf(now)), day,
			atClockTime(day, clock, now).Unix(), dayStart(day, zone), nextWeekday(day, clock.Hour%7), addMonths(day, clock.Minute-30))
	}
	bloodanswers.Check(t, "core/dates", answers.cases)
}

// optional is "" for nil, else the value.
func optional[Value any](value *Value) string {
	if value == nil {
		return ""
	}
	return fmt.Sprint(*value)
}

func TestBloodAnswersTypedTimes(t *testing.T) {
	answers := newAnswers(2)
	var pieces []string
	for _, phrases := range append(append(append(append(append(append([][]string{}, weekdayWords...), monthWords...), numberWords...),
		unitWords[minutesUnit], unitWords[hoursUnit], unitWords[daysUnit], unitWords[weeksUnit], unitWords[monthsUnit]),
		todayWords, tomorrowWords, dayAfterTomorrowWords, weekendWords, englishWeekdays, inWords, nextBefore, nextAfter, beforeADay),
		atWords, hourWordsAfter, afternoonAfter, morningAfter, noonWords, midnightWords) {
		pieces = append(pieces, phrases...)
	}
	others := []string{"call", "Anna", "10", "9:30", "15", "3pm", "11:15am", "10h30", "10.30", "12", "31", "1st", "22nd", "2h", "15min", "3d",
		"fri", "thurs", "décembre", "nächsten", "mañana", "12/12", "31/2", "2026-12-24", "tonight", "tmr", "24:00", "12pm", "12am", "9,", "+3",
		"-2", "0", "99", "10:5", ":30", "am", "5h", "à", "dell'", "noon.", "12.", "dec", "2"}
	typed := []string{"call Anna tomorrow 10", "domani alle 15", "in 3 days", "tra una settimana", "next month", "le 12 décembre",
		"nächsten Freitag um 9 Uhr", "sat 9am", "in 2 hours", "in 2h", "12 dec 9am", "dec 12", "noon", "next week", "this weekend", "weekend",
		"12/12", "2026-12-12 14:30", "tonight", "fri 2pm", "29 feb", "31 nov", "", "  ", "in", "in 3", "el mes que viene", "9.30pm", "13pm"}
	for len(typed) < 2500 {
		var words []string
		for range 1 + answers.random.IntN(4) {
			if answers.random.IntN(5) < 2 {
				words = append(words, pick(answers.random, others...))
			} else {
				words = append(words, pick(answers.random, pieces...))
			}
		}
		typed = append(typed, strings.Join(words, " "))
	}
	for _, text := range typed {
		zone := answers.zone(t)
		now := time.Unix(answers.moment(), 0).In(zone)
		when := readTypedWhen(text, now)
		wordsLeft, day := takeTypedDay(text, now)
		var later []string
		if choice := typedLaterTime(text, now); choice != nil {
			later = []string{choice.Name, choice.TimeLabel, fmt.Sprint(choice.Until)}
		}
		answers.add([]string{zone.String(), fmt.Sprint(now.Unix()), text},
			when.wordsLeft, optional(when.day), optional(when.time), wordsLeft, optional(day), strings.Join(later, "|"))
	}
	bloodanswers.Check(t, "core/typed_times", answers.cases)
}

// madeUpRule is a repeat rule, now and then one that Scritto doesn't understand.
func (answers *answersIn) madeUpRule(start time.Time) string {
	random := answers.random
	some := func(from ...string) string {
		picked := pick(random, from...)
		for random.IntN(2) == 0 {
			picked += "," + pick(random, from...)
		}
		return picked
	}
	parts := []string{"FREQ=" + pick(random, "DAILY", "WEEKLY", "WEEKLY", "MONTHLY", "MONTHLY", "YEARLY", "yearly", "HOURLY")}
	for _, part := range []string{
		"INTERVAL=" + pick(random, "1", "2", "3", "5", "0", "x"),
		"COUNT=" + pick(random, "1", "4", "10", "0"),
		"UNTIL=" + pick(random, start.AddDate(0, 2, 3).Format("20060102"), start.AddDate(0, 3, 0).Format("20060102T150405Z"),
			start.AddDate(1, 0, 0).Format("20060102T150405"), "2026"),
		"BYDAY=" + some("MO", "TU", "WE", "TH", "fr", "SA", "SU", "2MO", "-1FR", "+1TU", "5SU", "-5WE", "XX"),
		"BYMONTHDAY=" + some("1", "15", "31", "-1", "-31", "30", "0", "40"),
		"BYMONTH=" + some("1", "2", "6", "12", "13"),
		"WKST=SU", "BYSETPOS=1", "",
	} {
		if random.IntN(4) == 0 {
			parts = append(parts, part)
		}
	}
	return strings.Join(parts, ";")
}

func TestBloodAnswersRepeats(t *testing.T) {
	answers := newAnswers(3)
	for range 500 {
		zone := answers.zone(t)
		start := time.Unix(answers.moment(), 0).In(zone)
		event := repeatingEvent{startsAt: start.Unix(), timeZone: zone, repeatRule: answers.madeUpRule(start), isAllDay: answers.random.IntN(3) == 0}
		if event.isAllDay {
			event.startsAt = allDaySeconds(dateOf(start))
		}
		from := event.startsAt + answers.random.Int64N(500*86_400) - 100*86_400
		until := from + answers.random.Int64N(200*86_400)
		if all := startsBetween(event, event.startsAt, until); len(all) > 2 {
			event.skippedStarts = []int64{all[len(all)/2], all[len(all)-1]}
		}
		starts := startsBetween(event, from, until)
		answers.add([]string{zone.String(), fmt.Sprint(event.startsAt), event.repeatRule, fmt.Sprint(event.isAllDay), joined(event.skippedStarts),
			fmt.Sprint(from), fmt.Sprint(until)}, repeatLabel(event.repeatRule), len(starts), joined(starts[:min(len(starts), 12)]))
	}
	bloodanswers.Check(t, "core/repeats", answers.cases)
}

// joined are the numbers with spaces between.
func joined(numbers []int64) string {
	return strings.Trim(fmt.Sprint(numbers), "[]")
}

func TestBloodAnswersCalendars(t *testing.T) {
	answers := newAnswers(4)
	random := answers.random
	times := []string{"20261203T150000", "20261203T150000Z", "20261203", " 20261208 ", "20270328T023000", "20261025T023000", "2026-12-03", "", "20261303T150000", "20261203T250000"}
	texts := []string{"Call with Kiko\\, phase 2", "Città: è già sera, ça va? Über Größe und Maß, señor", "a\\nb\\Nc\\\\d\\;e", "", "Ünï " + strings.Repeat("très long ", 14),
		"https://zoom.us/j/1?a=b:c", "one: two; three"}
	for range 250 {
		zone := answers.zone(t)
		property := func(name string) string {
			return name + pick(random, "", "", ";TZID=Europe/Rome", ";TZID=\"America/New_York\"", ";VALUE=DATE", ";TZID=Nowhere/City", ";X=\"a:b;c\";tzid=Asia/Kolkata") +
				":" + pick(random, times...)
		}
		var text strings.Builder
		line := func(line string) {
			if len(line) > 60 && random.IntN(2) == 0 {
				line = line[:20] + "\r\n " + line[20:]
			}
			text.WriteString(line + pick(random, "\r\n", "\r\n", "\n"))
		}
		line("BEGIN:VCALENDAR")
		line("PRODID:-//Other app//EN")
		for range 1 + random.IntN(2) {
			line("BEGIN:VEVENT")
			for _, one := range []string{"UID:call-1", property("DTSTART"), property("DTSTART"), property("DTEND"), "DURATION:" + pick(random, "PT1H30M", "P1D", "P1W", "-PT5M", "x", "P", "PT", "P1X", "+P1DT2H"),
				"SUMMARY:" + pick(random, texts...), "LOCATION;LANGUAGE=it:" + pick(random, texts...), "description:" + pick(random, texts...),
				"RRULE:" + answers.madeUpRule(time.Unix(answers.moment(), 0)), property("EXDATE"), property("EXDATE") + "," + pick(random, times...),
				property("RECURRENCE-ID"), "ATTENDEE;CN=Anna:mailto:anna@kiko.example", "no colon", ""} {
				if random.IntN(3) > 0 {
					line(one)
				}
			}
			if random.IntN(2) == 0 {
				line("BEGIN:VALARM")
				line("TRIGGER" + pick(random, "", "", ";RELATED=END", ";VALUE=DATE-TIME") + ":" + pick(random, "-PT10M", "-P1D", "PT0S", "PT5M", "-PT30S", "20261203T150000Z"))
				line("END:VALARM")
			}
			line("END:VEVENT")
		}
		if random.IntN(20) > 0 {
			line("END:VCALENDAR")
		}
		calendar, found := parseCalendar(text.String())
		var events []string
		for _, event := range eventsIn(calendar, zone) {
			events = append(events, strings.Join([]string{event.uid, event.title, fmt.Sprint(event.startsAt), fmt.Sprint(event.endsAt), fmt.Sprint(event.isAllDay),
				event.timeZone, event.location, event.notes, event.repeatRule, optional(event.repeatsUntil), joined(event.skippedStarts),
				fmt.Sprint(event.isChangedRepeat), optional(event.alertMinutesBefore)}, "|"))
		}
		toWrite := eventToWrite{uid: "new", title: pick(random, "Dinner", "a,b;c\\d\ne"), startsAt: answers.moment(), isAllDay: random.IntN(2) == 0,
			location: pick(random, "", "Rome"), notes: pick(random, "", "Bring wine 🍷"+strings.Repeat("é", 90))}
		toWrite.endsAt = toWrite.startsAt + 3600
		if minutes := random.Int64N(20); random.IntN(2) == 0 {
			toWrite.alertMinutesBefore = &minutes
		}
		answers.add([]string{zone.String(), fmt.Sprint(toWrite.startsAt), text.String(), toWrite.title, fmt.Sprint(toWrite.isAllDay), toWrite.location,
			toWrite.notes, optional(toWrite.alertMinutesBefore)},
			found, strings.Join(events, "\n"), calendarTextFor(toWrite, text.String(), time.Unix(toWrite.startsAt+5, 0)))
	}
	bloodanswers.Check(t, "core/calendars", answers.cases)
}

func TestBloodAnswersSubjects(t *testing.T) {
	answers := newAnswers(5)
	pieces := []string{"Re:", "RE: ", "R:", "Re[2]:", "Re(3): ", "AW : ", "Fwd: ", "fw:", "I: ", "TR:", "WG: ", "Re：", "Re", "Re [2]:", "Re[x]:", "Re[]:", "Rè:", "re[2](3):",
		"Plan", "Order: 12", " ", "Città", "", "Refund:", "\u00a0", ":", "[list] "}
	for range 400 {
		subject := ""
		for range answers.random.IntN(6) {
			subject += pick(answers.random, pieces...)
		}
		answers.add([]string{subject}, replySubject(subject), forwardSubject(subject), shownSubject(subject), baseSubject(subject))
	}
	bloodanswers.Check(t, "core/subjects", answers.cases)
}

func TestBloodAnswersMeetings(t *testing.T) {
	answers := newAnswers(6)
	// Not a "<" of its own: the Go app stops when a link in "<>" comes right at the start or right after another.
	pieces := []string{"Join Zoom", " ", " ", "\n", "\n\n", "\r\n", "https://us02web.zoom.us/j/8123?pwd=x.", "https://teams.microsoft.com/meetingOptions/?a=1",
		"https://teams.microsoft.com/meet/39246163394474?p=fnv", "http://", "https://a", "https://www.example.it/uc/5xmille/", "\nSite: <https://www.example.it/uc>",
		"\nServe aiuto?<https://aka.ms/JoinTeamsMeeting?omkt=it-IT>", "Partecipa a: ", " | ", "Serve aiuto?", "[https://static.example.it/a%20b.jpg]", "[ http://static.example.it/firma.jpg ]",
		"________", "-::~:~::~:~", "====", "·····", "(https://meet.google.com/abc-defg-hij)", "\"https://meet.jit.si/Room\"", "https://evilzoom.us/j/1", "HTTPS://zoom.us/j/1",
		"https://user@WHEREBY.com:443/room", ">", "[", "]", "e così via…", "https://example.com/" + strings.Repeat("très-long/", 6) + "?q#f", "http://zoom.us", "\t", "http"}
	for range 600 {
		text := "Notes\n"
		for range 1 + answers.random.IntN(12) {
			text += pick(answers.random, pieces...)
		}
		address, service := findMeeting("Room 4", text)
		parts := []string{}
		for _, part := range TidyEventNotes(text) {
			parts = append(parts, part.Text, part.Address)
		}
		answers.add([]string{text}, address, service, strings.Join(parts, "|"), ShortAddress(text[6:]))
	}
	bloodanswers.Check(t, "core/meetings", answers.cases)
}

func TestBloodAnswersInvitations(t *testing.T) {
	answers := newAnswers(8)
	random := answers.random
	now := thursdayMorning(t)
	for range 300 {
		var ical strings.Builder
		line := func(text string) { ical.WriteString(text + "\r\n") }
		line("BEGIN:VCALENDAR")
		line(pick(random, "METHOD:REQUEST", "METHOD:request", "METHOD:CANCEL", "METHOD:REPLY", "METHOD:PUBLISH", "X-NOTHING:1"))
		for range 1 + random.IntN(2) {
			line("BEGIN:VEVENT")
			line(pick(random, "UID:review-42@example.com", "UID:review-42@example.com", "UID:other", "X-UID:none"))
			line(pick(random, "SEQUENCE:2", "SEQUENCE: 7 ", "SEQUENCE:x", "X-SEQ:1"))
			line(pick(random, "DTSTART:20261210T150000Z\r\nDTEND:20261210T160000Z", "DTSTART;VALUE=DATE:20261210", "X-START:1"))
			line("SUMMARY:" + pick(random, "Design review", `Lunch\, then a walk with a very long title that has to be folded somewhere`, ""))
			line("LOCATION:Room 2")
			line(pick(random, "ORGANIZER;CN=Anna Ferri:mailto:anna@example.com", `ORGANIZER;CN="Ferri, Anna":MAILTO:anna@example.com`,
				"ORGANIZER:anna@example.com", "ORGANIZER;CN=Me:mailto:me@example.com", "X-ORGANIZER:1"))
			line("ATTENDEE;CN=Anna Ferri;PARTSTAT=ACCEPTED:mailto:anna@example.com")
			line(pick(random, "ATTENDEE;PARTSTAT=NEEDS-ACTION;RSVP=TRUE:mailto:ME@example.com", "ATTENDEE;PARTSTAT=tentative;RSVP=false:mailto: me@example.com",
				"ATTENDEE;RSVP=true;PARTSTAT=DECLINED:mailto:me2@example.com", "X-ATTENDEE:1"))
			if random.IntN(8) == 0 {
				line("RECURRENCE-ID:20261210T150000Z")
			}
			line("END:VEVENT")
		}
		line("END:VCALENDAR")
		calendar, _ := parseCalendar(ical.String())
		myName := pick(random, "Marco Rossi", "Rossi; Marco", `Marco "M" Rossi`, "")
		var answer []any
		for _, invitation := range invitationsIn(calendar, []string{"me@example.com", "me2@example.com"}) {
			answer = append(answer, invitation.uid, invitation.title, invitation.location, invitation.startsAt, invitation.endsAt, invitation.isAllDay,
				invitation.method, invitation.sequence, invitation.organizerAddress, invitation.organizerName, invitation.myAddress,
				invitation.asksForReply, optional(invitation.answer),
				addressList([]mailmessage.Address{{Name: invitation.organizerName, Address: invitation.organizerAddress}}),
				invitationReplyText(invitation, tentativeAnswer, myName, now))
		}
		answers.add([]string{ical.String(), myName}, answer...)
	}
	bloodanswers.Check(t, "core/invitations", answers.cases)
}

// randomNote is a note of random blocks: some lines are to-dos, some of them the same as in other notes.
func (answers *answersIn) randomNote() string {
	random := answers.random
	text := func() string {
		return pick(random, "Call Anna", "Send the timeline", "Book the hall", " Pay  rent ", "TODO: confirm the date", "todo:x", "Todo:", "", "Perché <no> & \"sì\"")
	}
	var blocks func(depth int) []any
	blocks = func(depth int) []any {
		var made []any
		for range 1 + random.IntN(4) {
			switch kind := random.IntN(8); {
			case kind == 0:
				made = append(made, textBlock("heading", map[string]any{"level": 1 + random.IntN(3)}, text()))
			case kind == 1:
				made = append(made, map[string]any{"type": "paragraph", "content": []any{
					map[string]any{"type": "text", "text": text(), "marks": []any{map[string]any{"type": "bold"}}},
					map[string]any{"type": "hardBreak"}, map[string]any{"type": "text", "text": text()}}})
			case kind == 2 && depth < 3:
				made = append(made, map[string]any{"type": pick(random, "blockquote", "bulletList"), "content": blocks(depth + 1)})
			case kind <= 5 && depth < 3:
				var items []any
				for range 1 + random.IntN(3) {
					content := []any{textBlock("paragraph", nil, text())}
					if random.IntN(3) == 0 {
						content = append(content, blocks(depth+1)...)
					}
					items = append(items, map[string]any{"type": "taskItem", "attrs": map[string]any{"checked": random.IntN(2) == 0, "zoom": 1.50}, "content": content})
				}
				made = append(made, map[string]any{"type": "taskList", "content": items})
			default:
				made = append(made, textBlock(pick(random, "paragraph", "paragraph", "codeBlock"), nil, text()))
			}
		}
		return made
	}
	return encodeJSON(map[string]any{"type": "doc", "content": blocks(0)})
}

func TestBloodAnswersNotes(t *testing.T) {
	answers := newAnswers(9)
	database := newTestDatabase(t)
	now := thursdayMorning(t)
	for range 60 {
		noteID := must[string](t)(startNote(database, nil, "", now))
		ask, answer := []string{}, []any{}
		for range 4 {
			document := answers.randomNote()
			ask = append(ask, document)
			if err := saveNote(database, noteID, document, now); err != nil {
				t.Fatal(err)
			}
			answer = append(answer, strings.Join(must[[]string](t)(queryStrings(database,
				`SELECT title || '|' || note_line || '|' || coalesce(done_at, 'open') FROM todos WHERE note_id = ?1 ORDER BY note_line, rowid`, noteID)), "\n"))
			// One to-do changes outside the note.
			mustExec(t, database, "UPDATE todos SET done_at = CASE WHEN done_at IS NULL THEN 1 END WHERE note_id = ?1 AND note_line = 1", noteID)
			detail := must[*NoteDetail](t)(readNoteDetail(database, noteID, now))
			answer = append(answer, detail.Title, detail.Document)
		}
		answers.add(ask, answer...)
	}
	for range 40 {
		title, passage := pick(answers.random, "Plans", " Two  words ", ""), pick(answers.random, "", "One\n\n Two \n\n\n\n", "a\nb")
		mustExec(t, database, "INSERT INTO calendars (id, name, colour, created_at) VALUES ('c', 'C', '', 0) ON CONFLICT DO NOTHING")
		mustExec(t, database, "INSERT OR REPLACE INTO events (id, calendar_id, uid, title, notes, starts_at, ends_at, updated_at) VALUES ('e', 'c', 'e', ?1, ?2, 0, 0, 0)", title, passage)
		var documents []any
		for _, noteID := range []string{must[string](t)(startNote(database, nil, passage, now)), must[string](t)(startTitledNote(database, title, now)),
			must[string](t)(startMeetingNote(database, "e", now)), must[string](t)(writeNote(database, nil, title, passage, now))} {
			documents = append(documents, must[*NoteDetail](t)(readNoteDetail(database, noteID, now)).Document)
			mustExec(t, database, "DELETE FROM notes WHERE id = ?1", noteID)
		}
		answers.add([]string{title, passage}, documents...)
	}
	bloodanswers.Check(t, "core/notes", answers.cases)
}

func TestBloodAnswersTypedTodos(t *testing.T) {
	answers := newAnswers(10)
	database := newTestDatabase(t)
	now := thursdayMorning(t)
	for _, name := range []string{"Work", "Climbing", "Èlite"} {
		must[string](t)(addTodoList(database, name, nil))
	}
	for range 300 {
		var words []string
		for range 1 + answers.random.IntN(6) {
			words = append(words, pick(answers.random, "call", "Anna", "#wo", "#climb", "#", "#new", "#èl", "#école", "tomorrow", "friday", "next week", "today", "10", "#WORK", "B2B"))
		}
		typed := strings.Join(words, " ")
		todo := must[TypedTodo](t)(readTypedTodo(database, typed, now))
		answers.add([]string{typed}, screenText(t, todo), wordsToSearchFor(todo.Title))
	}
	bloodanswers.Check(t, "core/typed_todos", answers.cases)
}
