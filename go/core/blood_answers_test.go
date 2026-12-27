package core

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"
	"time"

	"scritto/bloodanswers"
)

// What the calendar, to-dos, notes and connections answer to made-up input, for the tests of the Blood port.

func pick(random *rand.Rand, from ...string) string { return from[random.IntN(len(from))] }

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
