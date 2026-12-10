package core

import (
	"fmt"
	"os"
	"strings"
	"time"
)

// Date is a day on the calendar, without a time or a time zone.
type Date struct {
	Year  int
	Month time.Month
	Day   int
}

func dateOf(moment time.Time) Date {
	year, month, day := moment.Date()
	return Date{year, month, day}
}

// asTime is the day at midnight UTC, for arithmetic and formatting.
func (date Date) asTime() time.Time {
	return time.Date(date.Year, date.Month, date.Day, 0, 0, 0, 0, time.UTC)
}

func (date Date) addDays(days int) Date {
	return dateOf(date.asTime().AddDate(0, 0, days))
}

func (date Date) weekday() time.Weekday {
	return date.asTime().Weekday()
}

func (date Date) String() string {
	return fmt.Sprintf("%04d-%02d-%02d", date.Year, int(date.Month), date.Day)
}

func (date Date) before(other Date) bool {
	return daysBetween(date, other) > 0
}

func parseDate(text string) (Date, bool) {
	moment, err := time.Parse("2006-01-02", text)
	if err != nil {
		return Date{}, false
	}
	return dateOf(moment), true
}

func localTime(unixSeconds int64, now time.Time) time.Time {
	return time.Unix(unixSeconds, 0).In(now.Location())
}

// shortTimeLabel is "09:41" today, "Yesterday", "Mon" this week, "14 Mar" this year, "14 Mar 2025" before.
func shortTimeLabel(unixSeconds int64, now time.Time) string {
	moment := localTime(unixSeconds, now)
	daysAgo := daysBetween(dateOf(moment), dateOf(now))
	switch {
	case daysAgo <= 0:
		return moment.Format("15:04")
	case daysAgo == 1:
		return "Yesterday"
	case daysAgo < 7:
		return moment.Format("Mon")
	case moment.Year() == now.Year():
		return moment.Format("2 Jan")
	}
	return moment.Format("2 Jan 2006")
}

// fullTimeLabel is "Thursday 3 December 2026, 09:41".
func fullTimeLabel(unixSeconds int64, now time.Time) string {
	return localTime(unixSeconds, now).Format("Monday 2 January 2006, 15:04")
}

// daySectionLabel is the group a list row falls in: "Today", "Yesterday",
// "Earlier this week", then one group per month ("November", "November 2025").
func daySectionLabel(unixSeconds int64, now time.Time) string {
	moment := localTime(unixSeconds, now)
	daysAgo := daysBetween(dateOf(moment), dateOf(now))
	switch {
	case daysAgo <= 0:
		return "Today"
	case daysAgo == 1:
		return "Yesterday"
	case daysAgo < 7:
		return "Earlier this week"
	case moment.Year() == now.Year():
		return moment.Month().String()
	}
	return fmt.Sprintf("%s %d", moment.Month(), moment.Year())
}

// longDateLabel is "Thursday 3 December".
func longDateLabel(now time.Time) string {
	return now.Format("Monday 2 January")
}

// laterLabel is "Today, 18:00", "Tomorrow, 09:00", "Sat 5 Dec, 09:00", "Tue 5 Jan 2027, 12:00".
func laterLabel(moment time.Time, now time.Time) string {
	moment = moment.In(now.Location())
	var day string
	switch daysBetween(dateOf(now), dateOf(moment)) {
	case 0:
		day = "Today"
	case 1:
		day = "Tomorrow"
	default:
		if moment.Year() == now.Year() {
			day = moment.Format("Mon 2 Jan")
		} else {
			day = moment.Format("Mon 2 Jan 2006")
		}
	}
	return day + ", " + moment.Format("15:04")
}

// dayLabel is "Today", "Tomorrow", "Yesterday", "Fri" within the coming week, "Tue 8 Dec", "Tue 5 Jan 2027".
func dayLabel(day Date, today Date) string {
	days := daysBetween(today, day)
	switch {
	case days == 0:
		return "Today"
	case days == 1:
		return "Tomorrow"
	case days == -1:
		return "Yesterday"
	case days >= 2 && days <= 6:
		return day.asTime().Format("Mon")
	case day.Year == today.Year:
		return day.asTime().Format("Mon 2 Jan")
	}
	return day.asTime().Format("Mon 2 Jan 2006")
}

// dayHeading is "Today", "Tomorrow", "Saturday 5 December".
func dayHeading(day Date, today Date) string {
	switch daysBetween(today, day) {
	case 0:
		return "Today"
	case 1:
		return "Tomorrow"
	}
	if day.Year == today.Year {
		return day.asTime().Format("Monday 2 January")
	}
	return day.asTime().Format("Monday 2 January 2006")
}

func daysBetween(earlier Date, later Date) int {
	return int(later.asTime().Sub(earlier.asTime()).Hours() / 24)
}

// zoneName is the IANA name of now's zone, such as "Europe/Rome", or empty when it has none.
func zoneName(now time.Time) string {
	name := now.Location().String()
	if name != "Local" {
		return name
	}
	if zone := os.Getenv("TZ"); zone != "" {
		return zone
	}
	target, err := os.Readlink("/etc/localtime")
	if err != nil {
		return ""
	}
	_, name, found := strings.Cut(target, "zoneinfo/")
	if !found {
		return ""
	}
	return name
}
