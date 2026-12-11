package core

// The days a repeating event happens on, from its RRULE (RFC 5545 3.3.10).
// Daily, weekly, monthly and yearly repeats with an interval, a count or an
// end, weekdays, days of the month and months are understood. A rule with
// other parts shows only the first time.

import (
	"slices"
	"strconv"
	"strings"
	"time"
)

// mostPeriods is how far a repeat is followed before giving up, in periods.
const mostPeriods = 20_000

type repeatingEvent struct {
	startsAt int64
	isAllDay bool
	// timeZone is the zone the repeats keep their time of day in.
	timeZone      *time.Location
	repeatRule    string
	skippedStarts []int64
}

type repeatFrequency int

const (
	repeatsDaily repeatFrequency = iota
	repeatsWeekly
	repeatsMonthly
	repeatsYearly
)

type nthWeekday struct {
	nth     int
	weekday time.Weekday
}

type repeatRule struct {
	frequency repeatFrequency
	interval  int
	count     *int
	until     *int64
	weekdays  []nthWeekday
	monthDays []int
	months    []int
}

// startsBetween are the starts of the times the event happens from from
// (inclusive) to until (exclusive).
func startsBetween(event repeatingEvent, from int64, until int64) []int64 {
	rule, found := parseRepeatRule(event.repeatRule)
	if !found {
		if event.startsAt >= from && event.startsAt < until {
			return []int64{event.startsAt}
		}
		return nil
	}
	var first time.Time
	if event.isAllDay {
		first = allDayDate(event.startsAt).asTime()
	} else {
		first = time.Unix(event.startsAt, 0).In(event.timeZone)
	}
	firstDay := dateOf(first)

	var starts []int64
	happened := 0
	for period := 0; period < mostPeriods; period++ {
		days := daysInPeriod(rule, firstDay, period*rule.interval)
		for _, day := range days {
			var start int64
			if event.isAllDay {
				start = allDaySeconds(day)
			} else {
				start = time.Date(day.Year, day.Month, day.Day, first.Hour(), first.Minute(), first.Second(), 0, event.timeZone).Unix()
			}
			if start < event.startsAt {
				continue
			}
			happened++
			pastTheCount := rule.count != nil && happened > *rule.count
			pastTheEnd := rule.until != nil && start > *rule.until
			if pastTheCount || pastTheEnd || start >= until {
				return starts
			}
			if start >= from && !slices.Contains(event.skippedStarts, start) {
				starts = append(starts, start)
			}
		}
	}
	return starts
}

func parseRepeatRule(text string) (repeatRule, bool) {
	rule := repeatRule{interval: 1}
	hasFrequency := false
	for _, part := range strings.Split(text, ";") {
		if part == "" {
			continue
		}
		key, value, found := strings.Cut(part, "=")
		if !found {
			return rule, false
		}
		switch strings.ToUpper(key) {
		case "FREQ":
			hasFrequency = true
			frequencies := map[string]repeatFrequency{"DAILY": repeatsDaily, "WEEKLY": repeatsWeekly, "MONTHLY": repeatsMonthly, "YEARLY": repeatsYearly}
			frequency, known := frequencies[strings.ToUpper(value)]
			if !known {
				return rule, false
			}
			rule.frequency = frequency
		case "INTERVAL":
			interval, err := strconv.Atoi(value)
			if err != nil || interval <= 0 {
				return rule, false
			}
			rule.interval = interval
		case "COUNT":
			count, err := strconv.Atoi(value)
			if err != nil {
				return rule, false
			}
			rule.count = &count
		case "UNTIL":
			rule.until = untilSeconds(value)
		case "BYDAY":
			rule.weekdays = nil
			for _, item := range strings.Split(value, ",") {
				weekday, found := parseNthWeekday(item)
				if !found {
					return rule, false
				}
				rule.weekdays = append(rule.weekdays, weekday)
			}
		case "BYMONTHDAY", "BYMONTH":
			var numbers []int
			for _, item := range strings.Split(value, ",") {
				number, err := strconv.Atoi(item)
				if err != nil {
					return rule, false
				}
				numbers = append(numbers, number)
			}
			if strings.ToUpper(key) == "BYMONTH" {
				rule.months = numbers
			} else {
				rule.monthDays = numbers
			}
		case "WKST":
		default:
			return rule, false
		}
	}
	return rule, hasFrequency
}

func mondayZeroOffset(weekday time.Weekday) int {
	return (int(weekday) + 6) % 7
}

// daysInPeriod are the days of one period (a day, a week, a month or a year)
// steps periods after the first, in order.
func daysInPeriod(rule repeatRule, firstDay Date, steps int) []Date {
	switch rule.frequency {
	case repeatsDaily:
		return []Date{firstDay.addDays(steps)}
	case repeatsWeekly:
		monday := firstDay.addDays(-mondayZeroOffset(firstDay.weekday()) + steps*7)
		weekdays := []time.Weekday{firstDay.weekday()}
		if len(rule.weekdays) > 0 {
			weekdays = nil
			for _, item := range rule.weekdays {
				weekdays = append(weekdays, item.weekday)
			}
		}
		var days []Date
		for _, weekday := range weekdays {
			days = append(days, monday.addDays(mondayZeroOffset(weekday)))
		}
		slices.SortFunc(days, compareDates)
		return days
	case repeatsMonthly:
		monthStart := dateOf(time.Date(firstDay.Year, firstDay.Month+time.Month(steps), 1, 0, 0, 0, 0, time.UTC))
		return daysInMonth(rule, monthStart, firstDay.Day)
	}
	year := firstDay.Year + steps
	months := []int{int(firstDay.Month)}
	if len(rule.months) > 0 {
		months = rule.months
	}
	var days []Date
	for _, month := range months {
		if month < 1 || month > 12 {
			continue
		}
		days = append(days, daysInMonth(rule, Date{year, time.Month(month), 1}, firstDay.Day)...)
	}
	return days
}

func compareDates(first Date, second Date) int {
	return first.asTime().Compare(second.asTime())
}

func lengthOfMonth(monthStart Date) int {
	return time.Date(monthStart.Year, monthStart.Month+1, 0, 0, 0, 0, 0, time.UTC).Day()
}

// daysInMonth are the days of the month a rule picks, or usualDay (skipped
// where the month is too short).
func daysInMonth(rule repeatRule, monthStart Date, usualDay int) []Date {
	length := lengthOfMonth(monthStart)
	var days []Date
	for _, monthDay := range rule.monthDays {
		day := monthDay
		if monthDay < 0 {
			day = length + monthDay + 1
		}
		if day >= 1 && day <= length {
			days = append(days, Date{monthStart.Year, monthStart.Month, day})
		}
	}
	for _, item := range rule.weekdays {
		var matching []Date
		for day := 1; day <= length; day++ {
			date := Date{monthStart.Year, monthStart.Month, day}
			if date.weekday() == item.weekday {
				matching = append(matching, date)
			}
		}
		switch {
		case item.nth == 0:
			days = append(days, matching...)
		case item.nth > 0 && item.nth <= len(matching):
			days = append(days, matching[item.nth-1])
		case item.nth < 0 && -item.nth <= len(matching):
			days = append(days, matching[len(matching)+item.nth])
		}
	}
	if len(rule.monthDays) == 0 && len(rule.weekdays) == 0 && usualDay <= length {
		days = append(days, Date{monthStart.Year, monthStart.Month, usualDay})
	}
	slices.SortFunc(days, compareDates)
	return slices.Compact(days)
}

var weekdaysByCode = map[string]time.Weekday{
	"MO": time.Monday, "TU": time.Tuesday, "WE": time.Wednesday, "TH": time.Thursday,
	"FR": time.Friday, "SA": time.Saturday, "SU": time.Sunday,
}

// parseNthWeekday reads `MO`, `2MO` (the second Monday), `-1FR` (the last Friday).
func parseNthWeekday(text string) (nthWeekday, bool) {
	if len(text) < 2 {
		return nthWeekday{}, false
	}
	weekday, found := weekdaysByCode[strings.ToUpper(text[len(text)-2:])]
	if !found {
		return nthWeekday{}, false
	}
	nth := 0
	if prefix := text[:len(text)-2]; prefix != "" {
		number, err := strconv.Atoi(prefix)
		if err != nil {
			return nthWeekday{}, false
		}
		nth = number
	}
	return nthWeekday{nth, weekday}, true
}

func untilSeconds(value string) *int64 {
	if len(value) == 8 {
		date, found := parseCompactDate(value)
		if !found {
			return nil
		}
		seconds := allDaySeconds(date) + 86_399
		return &seconds
	}
	moment, err := time.Parse("20060102T150405", strings.TrimRight(value, "Z"))
	if err != nil {
		return nil
	}
	seconds := moment.Unix()
	return &seconds
}

func parseCompactDate(text string) (Date, bool) {
	moment, err := time.Parse("20060102", text)
	if err != nil {
		return Date{}, false
	}
	return dateOf(moment), true
}

// repeatLabel is "Every week on Mon and Thu", "Every day", "Every 2 months".
func repeatLabel(text string) string {
	rule, found := parseRepeatRule(text)
	if !found {
		if text == "" {
			return ""
		}
		return "Repeats"
	}
	unit := []string{"day", "week", "month", "year"}[rule.frequency]
	label := "Every " + unit
	if rule.interval != 1 {
		label = "Every " + strconv.Itoa(rule.interval) + " " + unit + "s"
	}
	if rule.frequency == repeatsWeekly && len(rule.weekdays) > 0 {
		var names []string
		for _, item := range rule.weekdays {
			names = append(names, item.weekday.String()[:3])
		}
		label += " on " + strings.Join(names, " and ")
	}
	return label
}
