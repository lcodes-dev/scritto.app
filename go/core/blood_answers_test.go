package core

import (
	"fmt"
	"math/rand/v2"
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
