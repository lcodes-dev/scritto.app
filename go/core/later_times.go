package core

// When a conversation comes back from Later: the preset choices, and times
// typed in plain words ("fri 9am", "in 2 days", "tomorrow 14:30", "12 dec").

import (
	"strconv"
	"strings"
	"time"
	"unicode"
)

type LaterChoice struct {
	// Name is "Tomorrow", or the typed words.
	Name string `json:"name"`
	// TimeLabel is "Fri 4 Dec, 09:00".
	TimeLabel string `json:"timeLabel"`
	Until     int64  `json:"until"`
}

var laterMorning = ClockTime{Hour: 9, Minute: 0}
var laterEvening = ClockTime{Hour: 18, Minute: 0}

var laterWeekdays = []string{"monday", "tuesday", "wednesday", "thursday", "friday", "saturday", "sunday"}
var laterMonths = []string{"jan", "feb", "mar", "apr", "may", "jun", "jul", "aug", "sep", "oct", "nov", "dec"}

func laterPresets(now time.Time) []LaterChoice {
	today := dateOf(now)
	laterToday := atClockTime(today, laterEvening, now)
	if !laterToday.After(now) {
		laterToday = now.Add(3 * time.Hour)
	}
	return []LaterChoice{
		laterChoice("Later today", laterToday, now),
		laterChoice("Tomorrow", atClockTime(today.addDays(1), laterMorning, now), now),
		laterChoice("This weekend", atClockTime(nextWeekday(today, 5), laterMorning, now), now),
		laterChoice("Next week", atClockTime(nextWeekday(today, 0), laterMorning, now), now),
	}
}

// typedLaterTime is the moment typed words mean, if they make sense as a future time.
func typedLaterTime(typed string, now time.Time) *LaterChoice {
	typed = strings.ToLower(strings.TrimSpace(typed))
	words := strings.Fields(typed)
	moment, found := laterMomentOf(words, now)
	if !found {
		moment, found = momentInAnyLanguage(typed, now)
	}
	if !found || !moment.After(now) {
		return nil
	}
	choice := laterChoice(typed, moment, now)
	return &choice
}

func laterMomentOf(words []string, now time.Time) (time.Time, bool) {
	today := dateOf(now)
	switch {
	case len(words) == 3 && words[0] == "in":
		amount, err := strconv.Atoi(words[1])
		if err != nil {
			return time.Time{}, false
		}
		return inAmount(amount, words[2], now)
	case len(words) == 2 && words[0] == "in":
		digits := strings.TrimRightFunc(words[1], unicode.IsLetter)
		amount, err := strconv.Atoi(digits)
		if err != nil {
			return time.Time{}, false
		}
		return inAmount(amount, words[1][len(digits):], now)
	case len(words) == 1 && words[0] == "tonight":
		return atClockTime(today, ClockTime{Hour: 20}, now), true
	case len(words) == 2 && words[0] == "next" && words[1] == "week":
		return atClockTime(nextWeekday(today, 0), laterMorning, now), true
	case len(words) == 1 && words[0] == "weekend", len(words) == 2 && words[0] == "this" && words[1] == "weekend":
		return atClockTime(nextWeekday(today, 5), laterMorning, now), true
	}
	return dayAndTime(words, now)
}

// momentInAnyLanguage reads times as typed in the languages Scritto knows: "tra 2 minuti", "domani alle 15".
func momentInAnyLanguage(typed string, now time.Time) (time.Time, bool) {
	when := readTypedWhen(typed, now)
	if strings.TrimSpace(when.wordsLeft) != "" || (when.day == nil && when.time == nil) {
		return time.Time{}, false
	}
	day := dateOf(now)
	if when.day != nil {
		day = *when.day
	}
	clock := laterMorning
	if when.time != nil {
		clock = *when.time
	}
	moment := atClockTime(day, clock, now)
	if when.day == nil && !moment.After(now) {
		moment = atClockTime(day.addDays(1), clock, now)
	}
	return moment, true
}

func laterChoice(name string, moment time.Time, now time.Time) LaterChoice {
	return LaterChoice{Name: name, TimeLabel: laterLabel(moment, now), Until: moment.Unix()}
}

func inAmount(amount int, unit string, now time.Time) (time.Time, bool) {
	switch unit {
	case "m", "min", "mins", "minute", "minutes":
		return now.Add(time.Duration(amount) * time.Minute), true
	case "h", "hour", "hours":
		return now.Add(time.Duration(amount) * time.Hour), true
	case "d", "day", "days":
		return now.AddDate(0, 0, amount), true
	case "w", "week", "weeks":
		return now.AddDate(0, 0, 7*amount), true
	}
	return time.Time{}, false
}

// dayAndTime reads a day ("tomorrow", "fri", "12 dec", "12/12", "2026-12-12"), a time ("9am", "14:30"), or both.
func dayAndTime(words []string, now time.Time) (time.Time, bool) {
	var day *Date
	var clock *ClockTime
	switch len(words) {
	case 1:
		if typedTime, isTime := timeOfDay(words[0]); isTime {
			clock = &typedTime
		} else if named, isDay := dayNamed(words, now); isDay {
			day = &named
		} else {
			return time.Time{}, false
		}
	case 2:
		if typedTime, isTime := timeOfDay(words[1]); isTime {
			named, isDay := dayNamed(words[:1], now)
			if !isDay {
				return time.Time{}, false
			}
			day, clock = &named, &typedTime
		} else if named, isDay := dayNamed(words, now); isDay {
			day = &named
		} else {
			return time.Time{}, false
		}
	case 3:
		named, isDay := dayNamed(words[:2], now)
		typedTime, isTime := timeOfDay(words[2])
		if !isDay || !isTime {
			return time.Time{}, false
		}
		day, clock = &named, &typedTime
	default:
		return time.Time{}, false
	}
	if day != nil {
		if clock == nil {
			clock = &laterMorning
		}
		return atClockTime(*day, *clock, now), true
	}
	today := atClockTime(dateOf(now), *clock, now)
	if today.After(now) {
		return today, true
	}
	return atClockTime(dateOf(now).addDays(1), *clock, now), true
}

func dayNamed(words []string, now time.Time) (Date, bool) {
	today := dateOf(now)
	if len(words) == 1 {
		word := words[0]
		switch word {
		case "today":
			return today, true
		case "tomorrow", "tmr":
			return today.addDays(1), true
		}
		for weekday, name := range laterWeekdays {
			if len(word) >= 3 && strings.HasPrefix(name, word) {
				return nextWeekday(today, weekday), true
			}
		}
		if date, isDate := parseDate(word); isDate {
			return date, true
		}
		if day, month, isPair := strings.Cut(word, "/"); isPair {
			dayNumber, dayErr := strconv.Atoi(day)
			monthNumber, monthErr := strconv.Atoi(month)
			if dayErr != nil || monthErr != nil {
				return Date{}, false
			}
			return nextDate(dayNumber, monthNumber, today)
		}
	}
	if len(words) == 2 {
		monthOf := func(word string) (int, bool) {
			for index, month := range laterMonths {
				if strings.HasPrefix(word, month) {
					return index + 1, true
				}
			}
			return 0, false
		}
		if day, err := strconv.Atoi(words[0]); err == nil {
			if month, isMonth := monthOf(words[1]); isMonth {
				return nextDate(day, month, today)
			}
		}
		if month, isMonth := monthOf(words[0]); isMonth {
			if day, err := strconv.Atoi(words[1]); err == nil {
				return nextDate(day, month, today)
			}
		}
	}
	return Date{}, false
}

// timeOfDay reads "9am", "9:30", "14:30", "9.30pm" or "noon".
func timeOfDay(word string) (ClockTime, bool) {
	if word == "noon" {
		return ClockTime{Hour: 12}, true
	}
	digits, addTwelve := word, false
	switch {
	case strings.HasSuffix(word, "am"):
		digits = strings.TrimSuffix(word, "am")
	case strings.HasSuffix(word, "pm"):
		digits, addTwelve = strings.TrimSuffix(word, "pm"), true
	case !strings.ContainsAny(word, ":."):
		return ClockTime{}, false
	}
	hourText, minuteText, hasMinutes := strings.Cut(digits, ":")
	if !hasMinutes {
		hourText, minuteText, hasMinutes = strings.Cut(digits, ".")
	}
	hour, err := strconv.Atoi(hourText)
	if err != nil {
		return ClockTime{}, false
	}
	minute := 0
	if hasMinutes {
		if minute, err = strconv.Atoi(minuteText); err != nil {
			return ClockTime{}, false
		}
	}
	if addTwelve && hour < 12 {
		hour += 12
	}
	if hour < 0 || hour > 23 || minute < 0 || minute > 59 {
		return ClockTime{}, false
	}
	return ClockTime{Hour: hour, Minute: minute}, true
}

// nextDate is this year's date, or next year's once it has passed.
func nextDate(day int, month int, today Date) (Date, bool) {
	if month < 1 || month > 12 {
		return Date{}, false
	}
	thisYear, isValid := validDate(today.Year, month, day)
	if !isValid {
		return Date{}, false
	}
	if !thisYear.before(today) {
		return thisYear, true
	}
	return validDate(today.Year+1, month, day)
}

func atClockTime(day Date, clock ClockTime, now time.Time) time.Time {
	return time.Date(day.Year, day.Month, day.Day, clock.Hour, clock.Minute, 0, 0, now.Location())
}
