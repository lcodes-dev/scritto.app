package core

// What the words typed in ⌘K would add ("call Anna tomorrow 10"), and the
// mail, to-dos and notes they find.

import (
	"database/sql"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const mostShownPerKind = 3
const moreMailPerPage = 10

type QuickCapture struct {
	// Title is the words without the day and time: "Call Anna".
	Title string `json:"title"`
	// Day is "2026-12-04", when a day or a time was typed.
	Day *string `json:"day"`
	// Time is "10:00", when a time was typed.
	Time *string `json:"time"`
	// StartsAt is the moment of Day and Time, for a reminder.
	StartsAt *int64 `json:"startsAt"`
	// WhenLabel is "Friday 4 December, 10:00".
	WhenLabel string `json:"whenLabel"`
	// CalendarLabel is "Free then", or "Busy then: Design review"; empty without a time.
	CalendarLabel string      `json:"calendarLabel"`
	Mail          []InboxRow  `json:"mail"`
	MailCount     int         `json:"mailCount"`
	Todos         []FoundTodo `json:"todos"`
	Notes         []NoteRow   `json:"notes"`
}

type FoundTodo struct {
	TodoID   string `json:"todoId"`
	Title    string `json:"title"`
	DueLabel string `json:"dueLabel"`
}

func readQuickCapture(runner sqlRunner, typed string, now time.Time) (QuickCapture, error) {
	var capture QuickCapture
	typedWhen := readTypedWhen(typed, now)
	typedTodo, err := readTypedTodo(runner, typedWhen.wordsLeft, now)
	if err != nil {
		return capture, err
	}
	clock := typedWhen.time
	today := dateOf(now)
	day := typedWhen.day
	if day == nil && clock != nil {
		secondsIntoToday := now.Hour()*3600 + now.Minute()*60 + now.Second()
		chosen := today
		if clock.Hour*3600+clock.Minute*60 <= secondsIntoToday {
			chosen = today.addDays(1)
		}
		day = &chosen
	}
	if day != nil && clock != nil {
		startsAt := atClockTime(*day, *clock, now).Unix()
		capture.StartsAt = &startsAt
		capture.WhenLabel = longDayLabel(*day, today) + ", " + clock.String()
		if capture.CalendarLabel, err = busyLabel(runner, startsAt, now); err != nil {
			return capture, err
		}
	} else if day != nil {
		capture.WhenLabel = longDayLabel(*day, today)
	}
	if day != nil {
		dayText := day.String()
		capture.Day = &dayText
	}
	if clock != nil {
		timeText := clock.String()
		capture.Time = &timeText
	}
	capture.Title = typedTodo.Title

	search := wordsToSearchFor(typedTodo.Title)
	if capture.Mail, capture.MailCount, err = readFoundMail(runner, search, 0, mostShownPerKind, now); err != nil {
		return capture, err
	}
	capture.Todos, capture.Notes = []FoundTodo{}, []NoteRow{}
	if search != "" {
		notes, err := readNotesScreen(runner, search, now)
		if err != nil {
			return capture, err
		}
		for _, group := range notes.Groups {
			for _, row := range group.Rows {
				if len(capture.Notes) < mostShownPerKind {
					capture.Notes = append(capture.Notes, row)
				}
			}
		}
		if capture.Todos, err = readOpenTodosTitled(runner, search, today); err != nil {
			return capture, err
		}
	}
	return capture, nil
}

// readMoreFoundMail is the found mail after the first alreadyShown rows, a page at a time.
func readMoreFoundMail(runner sqlRunner, typed string, alreadyShown int, now time.Time) ([]InboxRow, error) {
	typedWhen := readTypedWhen(typed, now)
	typedTodo, err := readTypedTodo(runner, typedWhen.wordsLeft, now)
	if err != nil {
		return nil, err
	}
	rows, _, err := readFoundMail(runner, wordsToSearchFor(typedTodo.Title), alreadyShown, moreMailPerPage, now)
	return rows, err
}

func readFoundMail(runner sqlRunner, search string, firstRowNumber int, rowCount int, now time.Time) ([]InboxRow, int, error) {
	if search == "" {
		return []InboxRow{}, 0, nil
	}
	screen, err := readInboxScreen(runner, InboxFilters{SearchText: search}, firstRowNumber, rowCount, now)
	return screen.Rows, screen.ConversationCount, err
}

// longDayLabel is "Today", "Tomorrow", else "Friday 4 December".
func longDayLabel(day Date, today Date) string {
	if label := dayLabel(day, today); label == "Today" || label == "Tomorrow" {
		return label
	}
	return day.asTime().Format("Monday 2 January")
}

func busyLabel(runner sqlRunner, startsAt int64, now time.Time) (string, error) {
	occurrences, err := readOccurrences(runner, startsAt, startsAt+30*60, now)
	if err != nil {
		return "", err
	}
	for _, occurrence := range occurrences {
		if !occurrence.isAllDay && occurrence.endsAt > startsAt {
			return "Busy then: " + occurrence.title, nil
		}
	}
	return "Free then", nil
}

// wordsToSearchFor are the names in what was typed ("call Anna" finds Anna), or all of it when it names nobody.
// A single letter searches nothing: it matches most of a mailbox.
func wordsToSearchFor(title string) string {
	words := strings.Fields(title)
	var names []string
	for index, word := range words {
		if first, _ := utf8.DecodeRuneInString(word); index > 0 && unicode.IsUpper(first) {
			names = append(names, word)
		}
	}
	search := strings.Join(words, " ")
	if len(names) > 0 {
		search = strings.Join(names, " ")
	}
	if utf8.RuneCountInString(search) < 2 {
		return ""
	}
	return search
}

func readOpenTodosTitled(runner sqlRunner, search string, today Date) ([]FoundTodo, error) {
	return queryAll(runner, func(rows *sql.Rows) (FoundTodo, error) {
		var todo FoundTodo
		var dueOn sql.NullString
		err := rows.Scan(&todo.TodoID, &todo.Title, &dueOn)
		if day := parseOptionalDate(dueOn); day != nil {
			todo.DueLabel = dayLabel(*day, today)
		}
		return todo, err
	}, `SELECT id, title, due_on FROM todos
         WHERE deleted_at IS NULL AND done_at IS NULL AND title LIKE '%' || ?1 || '%'
         ORDER BY coalesce(due_on, '9999') LIMIT ?2`, search, mostShownPerKind)
}
