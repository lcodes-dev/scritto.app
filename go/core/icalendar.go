package core

// Reading and writing iCalendar text (RFC 5545), the format CalDAV servers
// keep events in. Only what Scritto shows is understood; everything else in
// an event is kept as it was when Scritto changes it.

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// calendarComponent is a BEGIN:…/END:… block, such as VCALENDAR, VEVENT or VALARM.
type calendarComponent struct {
	name       string
	properties []calendarProperty
	components []calendarComponent
}

// calendarProperty is one line such as `DTSTART;TZID=Europe/Rome:20261203T150000`.
type calendarProperty struct {
	name       string
	parameters [][2]string
	// value is as written, with its escapes.
	value string
}

// eventFromServer is an event as the calendar shows it.
type eventFromServer struct {
	uid                string
	title              string
	startsAt           int64
	endsAt             int64
	isAllDay           bool
	timeZone           string
	location           string
	notes              string
	repeatRule         string
	repeatsUntil       *int64
	skippedStarts      []int64
	isChangedRepeat    bool
	alertMinutesBefore *int64
}

// eventToWrite is what Scritto writes for an event it made or changed.
type eventToWrite struct {
	uid                string
	title              string
	startsAt           int64
	endsAt             int64
	isAllDay           bool
	location           string
	notes              string
	alertMinutesBefore *int64
}

func parseCalendar(text string) (calendarComponent, bool) {
	var open []calendarComponent
	for _, line := range unfoldedLines(text) {
		property, found := parseCalendarProperty(line)
		if !found {
			continue
		}
		switch {
		case property.name == "BEGIN":
			open = append(open, calendarComponent{name: strings.ToUpper(property.value)})
		case property.name == "END":
			if len(open) == 0 {
				return calendarComponent{}, false
			}
			finished := open[len(open)-1]
			open = open[:len(open)-1]
			if len(open) == 0 {
				return finished, true
			}
			parent := &open[len(open)-1]
			parent.components = append(parent.components, finished)
		case len(open) > 0:
			current := &open[len(open)-1]
			current.properties = append(current.properties, property)
		}
	}
	return calendarComponent{}, false
}

func writeCalendar(component calendarComponent) string {
	var text strings.Builder
	writeCalendarComponent(component, &text)
	return text.String()
}

// eventsIn are the events in a calendar object. A repeating event changed on
// its own days comes with those days as separate events.
func eventsIn(calendar calendarComponent, localZone *time.Location) []eventFromServer {
	var eventComponents []calendarComponent
	for _, component := range calendar.components {
		if component.name == "VEVENT" {
			eventComponents = append(eventComponents, component)
		}
	}
	var changedRepeatStarts []int64
	for _, component := range eventComponents {
		if recurrenceID, found := component.property("RECURRENCE-ID"); found {
			if moment, found := calendarMoment(recurrenceID, localZone); found {
				changedRepeatStarts = append(changedRepeatStarts, moment.unixSeconds)
			}
		}
	}

	var events []eventFromServer
	for _, component := range eventComponents {
		startProperty, found := component.property("DTSTART")
		if !found {
			continue
		}
		start, found := calendarMoment(startProperty, localZone)
		if !found {
			continue
		}
		end := start.unixSeconds
		if start.isAllDay {
			end = start.unixSeconds + 86_400
		}
		if endProperty, found := component.property("DTEND"); found {
			if endMoment, found := calendarMoment(endProperty, localZone); found {
				end = endMoment.unixSeconds
			}
		} else if durationProperty, found := component.property("DURATION"); found {
			if duration, found := parseCalendarDuration(durationProperty.value); found {
				end = start.unixSeconds + duration
			}
		}
		_, isChangedRepeat := component.property("RECURRENCE-ID")
		repeatRule := component.text("RRULE")
		skippedStarts := []int64{}
		for _, property := range component.properties {
			if property.name != "EXDATE" {
				continue
			}
			for _, value := range strings.Split(property.value, ",") {
				single := property
				single.value = value
				if moment, found := calendarMoment(single, localZone); found {
					skippedStarts = append(skippedStarts, moment.unixSeconds)
				}
			}
		}
		if !isChangedRepeat {
			skippedStarts = append(skippedStarts, changedRepeatStarts...)
		}
		events = append(events, eventFromServer{
			uid:                component.text("UID"),
			title:              component.text("SUMMARY"),
			startsAt:           start.unixSeconds,
			endsAt:             max(end, start.unixSeconds),
			isAllDay:           start.isAllDay,
			timeZone:           start.timeZone,
			location:           component.text("LOCATION"),
			notes:              component.text("DESCRIPTION"),
			repeatsUntil:       repeatsUntil(repeatRule, localZone),
			repeatRule:         repeatRule,
			skippedStarts:      skippedStarts,
			isChangedRepeat:    isChangedRepeat,
			alertMinutesBefore: alertMinutesBefore(component),
		})
	}
	return events
}

// calendarTextFor is a new calendar object, or existing with the event's details replaced.
func calendarTextFor(event eventToWrite, existing string, now time.Time) string {
	calendar, found := calendarComponent{}, false
	if existing != "" {
		calendar, found = parseCalendar(existing)
	}
	if !found {
		calendar = calendarComponent{
			name: "VCALENDAR",
			properties: []calendarProperty{
				plainProperty("VERSION", "2.0"),
				plainProperty("PRODID", "-//Scritto//Scritto//EN"),
			},
		}
	}
	position := -1
	for index, component := range calendar.components {
		if _, isChanged := component.property("RECURRENCE-ID"); component.name == "VEVENT" && !isChanged {
			position = index
			break
		}
	}
	var component calendarComponent
	if position >= 0 {
		component = calendar.components[position]
		calendar.components = slices.Delete(calendar.components, position, position+1)
	} else {
		component = calendarComponent{name: "VEVENT", properties: []calendarProperty{plainProperty("UID", event.uid)}}
	}

	replaced := []string{"DTSTAMP", "DTSTART", "DTEND", "DURATION", "SUMMARY", "LOCATION", "DESCRIPTION"}
	component.properties = slices.DeleteFunc(component.properties, func(property calendarProperty) bool {
		return slices.Contains(replaced, property.name)
	})
	component.properties = append(component.properties, plainProperty("DTSTAMP", utcText(now.Unix())))
	if event.isAllDay {
		component.properties = append(component.properties, dateProperty("DTSTART", event.startsAt), dateProperty("DTEND", event.endsAt))
	} else {
		component.properties = append(component.properties,
			plainProperty("DTSTART", utcText(event.startsAt)), plainProperty("DTEND", utcText(event.endsAt)))
	}
	component.properties = append(component.properties, textProperty("SUMMARY", event.title))
	if event.location != "" {
		component.properties = append(component.properties, textProperty("LOCATION", event.location))
	}
	if event.notes != "" {
		component.properties = append(component.properties, textProperty("DESCRIPTION", event.notes))
	}

	if !sameOptionalInt(alertMinutesBefore(component), event.alertMinutesBefore) {
		component.components = slices.DeleteFunc(component.components, func(alarm calendarComponent) bool {
			return alarm.name == "VALARM"
		})
		if event.alertMinutesBefore != nil {
			component.components = append(component.components, calendarComponent{
				name: "VALARM",
				properties: []calendarProperty{
					plainProperty("ACTION", "DISPLAY"),
					textProperty("DESCRIPTION", event.title),
					plainProperty("TRIGGER", fmt.Sprintf("-PT%dM", *event.alertMinutesBefore)),
				},
			})
		}
	}
	calendar.components = slices.Insert(calendar.components, max(position, 0), component)
	return writeCalendar(calendar)
}

func sameOptionalInt(first *int64, second *int64) bool {
	if first == nil || second == nil {
		return first == nil && second == nil
	}
	return *first == *second
}

func (component calendarComponent) property(name string) (calendarProperty, bool) {
	for _, property := range component.properties {
		if property.name == name {
			return property, true
		}
	}
	return calendarProperty{}, false
}

// text is the property's text without its escapes, or "" when it's missing.
func (component calendarComponent) text(name string) string {
	property, found := component.property(name)
	if !found {
		return ""
	}
	return unescapeCalendarText(property.value)
}

func plainProperty(name string, value string) calendarProperty {
	return calendarProperty{name: name, value: value}
}

func textProperty(name string, text string) calendarProperty {
	return plainProperty(name, escapeCalendarText(text))
}

func dateProperty(name string, midnightUTC int64) calendarProperty {
	return calendarProperty{
		name:       name,
		parameters: [][2]string{{"VALUE", "DATE"}},
		value:      time.Unix(midnightUTC, 0).UTC().Format("20060102"),
	}
}

func (property calendarProperty) parameter(name string) (string, bool) {
	for _, parameter := range property.parameters {
		if strings.EqualFold(parameter[0], name) {
			return parameter[1], true
		}
	}
	return "", false
}

type calendarMomentValue struct {
	unixSeconds int64
	isAllDay    bool
	timeZone    string
}

// calendarMoment: a DATE becomes midnight UTC of that day. A time without a
// zone, or with a zone name Scritto doesn't know, is taken as local time.
func calendarMoment(property calendarProperty, localZone *time.Location) (calendarMomentValue, bool) {
	value := strings.TrimSpace(property.value)
	if kind, _ := property.parameter("VALUE"); kind == "DATE" || len(value) == 8 {
		date, err := time.Parse("20060102", value)
		if err != nil {
			return calendarMomentValue{}, false
		}
		return calendarMomentValue{unixSeconds: date.Unix(), isAllDay: true}, true
	}
	if utc, isUTC := strings.CutSuffix(value, "Z"); isUTC {
		moment, err := time.Parse("20060102T150405", utc)
		if err != nil {
			return calendarMomentValue{}, false
		}
		return calendarMomentValue{unixSeconds: moment.Unix()}, true
	}
	zone, timeZone := localZone, ""
	if name, found := property.parameter("TZID"); found {
		name = strings.Trim(name, `"`)
		if location, err := time.LoadLocation(name); err == nil && name != "" {
			zone, timeZone = location, name
		}
	}
	moment, err := time.ParseInLocation("20060102T150405", value, zone)
	if err != nil {
		return calendarMomentValue{}, false
	}
	return calendarMomentValue{unixSeconds: moment.Unix(), timeZone: timeZone}, true
}

// parseCalendarDuration reads `P1D`, `PT1H30M`, `-PT10M` as seconds.
func parseCalendarDuration(text string) (int64, bool) {
	sign := int64(1)
	if rest, found := strings.CutPrefix(text, "-"); found {
		sign, text = -1, rest
	} else {
		text = strings.TrimPrefix(text, "+")
	}
	text, found := strings.CutPrefix(text, "P")
	if !found {
		return 0, false
	}
	var seconds int64
	number := ""
	for _, character := range text {
		switch {
		case character >= '0' && character <= '9':
			number += string(character)
		case character == 'T':
		default:
			amount, err := strconv.ParseInt(number, 10, 64)
			if err != nil {
				return 0, false
			}
			number = ""
			unit := map[rune]int64{'W': 7 * 86_400, 'D': 86_400, 'H': 3_600, 'M': 60, 'S': 1}[character]
			if unit == 0 {
				return 0, false
			}
			seconds += amount * unit
		}
	}
	return sign * seconds, true
}

// alertMinutesBefore is the first alarm set some time before the start.
func alertMinutesBefore(event calendarComponent) *int64 {
	for _, alarm := range event.components {
		if alarm.name != "VALARM" {
			continue
		}
		trigger, found := alarm.property("TRIGGER")
		if !found {
			continue
		}
		if kind, _ := trigger.parameter("VALUE"); kind == "DATE-TIME" {
			continue
		}
		if related, _ := trigger.parameter("RELATED"); related == "END" {
			continue
		}
		duration, found := parseCalendarDuration(trigger.value)
		if !found {
			continue
		}
		if minutes := -duration / 60; minutes >= 0 {
			return &minutes
		}
	}
	return nil
}

func repeatsUntil(repeatRule string, localZone *time.Location) *int64 {
	for _, part := range strings.Split(repeatRule, ";") {
		until, found := strings.CutPrefix(part, "UNTIL=")
		if !found {
			continue
		}
		moment, found := calendarMoment(plainProperty("UNTIL", until), localZone)
		if !found {
			return nil
		}
		seconds := moment.unixSeconds
		if moment.isAllDay {
			seconds += 86_399
		}
		return &seconds
	}
	return nil
}

func utcText(unixSeconds int64) string {
	return time.Unix(unixSeconds, 0).UTC().Format("20060102T150405Z")
}

// unfoldedLines puts lines folded over several (continuations start with a
// space or a tab) back together.
func unfoldedLines(text string) []string {
	var lines []string
	for _, rawLine := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		rawLine = strings.TrimSuffix(rawLine, "\r")
		if len(rawLine) > 0 && (rawLine[0] == ' ' || rawLine[0] == '\t') && len(lines) > 0 {
			lines[len(lines)-1] += rawLine[1:]
		} else if strings.TrimSpace(rawLine) != "" {
			lines = append(lines, rawLine)
		}
	}
	return lines
}

func parseCalendarProperty(line string) (calendarProperty, bool) {
	inQuotes := false
	colon := -1
	for index, character := range line {
		if character == '"' {
			inQuotes = !inQuotes
		}
		if character == ':' && !inQuotes {
			colon = index
			break
		}
	}
	if colon < 0 {
		return calendarProperty{}, false
	}
	parts := strings.Split(line[:colon], ";")
	property := calendarProperty{name: strings.ToUpper(strings.TrimSpace(parts[0])), value: line[colon+1:]}
	for _, parameter := range parts[1:] {
		if key, value, found := strings.Cut(parameter, "="); found {
			property.parameters = append(property.parameters, [2]string{strings.ToUpper(strings.TrimSpace(key)), value})
		}
	}
	return property, true
}

func writeCalendarComponent(component calendarComponent, text *strings.Builder) {
	writeCalendarLine("BEGIN:"+component.name, text)
	for _, property := range component.properties {
		line := property.name
		for _, parameter := range property.parameters {
			line += ";" + parameter[0] + "=" + parameter[1]
		}
		writeCalendarLine(line+":"+property.value, text)
	}
	for _, child := range component.components {
		writeCalendarComponent(child, text)
	}
	writeCalendarLine("END:"+component.name, text)
}

// writeCalendarLine folds lines longer than 75 bytes, never inside a character.
func writeCalendarLine(line string, text *strings.Builder) {
	lineLength := 0
	for _, character := range line {
		size := utf8.RuneLen(character)
		if lineLength+size > 75 {
			text.WriteString("\r\n ")
			lineLength = 1
		}
		text.WriteRune(character)
		lineLength += size
	}
	text.WriteString("\r\n")
}

func escapeCalendarText(text string) string {
	return strings.NewReplacer(`\`, `\\`, ";", `\;`, ",", `\,`, "\n", `\n`).Replace(text)
}

func unescapeCalendarText(value string) string {
	var text strings.Builder
	escaped := false
	for _, character := range value {
		if escaped {
			if character == 'n' || character == 'N' {
				text.WriteByte('\n')
			} else {
				text.WriteRune(character)
			}
			escaped = false
			continue
		}
		if character == '\\' {
			escaped = true
			continue
		}
		text.WriteRune(character)
	}
	return text.String()
}

// allDaySeconds is midnight UTC of date, as all-day events keep their days.
func allDaySeconds(date Date) int64 {
	return date.asTime().Unix()
}

// allDayDate is the day an all-day time stands for.
func allDayDate(seconds int64) Date {
	return dateOf(time.Unix(seconds, 0).UTC())
}
