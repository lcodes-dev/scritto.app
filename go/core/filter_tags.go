package core

// Filters typed in a mail list's filter field: from:anna, to:sara, is:unread, has:attachment,
// before:1 dec, after:last month, on:2017. Dates are typed in plain words, in English, Italian
// and the other languages Scritto reads days in.

import (
	"strconv"
	"strings"
	"time"
)

// FilterTag is one filter applied in the filter field. Shown is what its tag says after the key.
type FilterTag struct {
	Key   string `json:"key"`
	Value string `json:"value"`
	Shown string `json:"shown"`
}

// FilterKeys are the keys the filter field knows, with what each does.
var FilterKeys = []FilterSuggestion{
	{Group: "Filters", Key: "from", Title: "from:", Detail: "mail from a person"},
	{Group: "Filters", Key: "to", Title: "to:", Detail: "mail to a person"},
	{Group: "Filters", Key: "is", Value: "unread", Title: "is:unread", Detail: "only unread mail"},
	{Group: "Filters", Key: "has", Value: "attachment", Title: "has:attachment", Detail: "only mail with files"},
	{Group: "Filters", Key: "after", Title: "after:", Detail: "since a day, a month or a year"},
	{Group: "Filters", Key: "before", Title: "before:", Detail: "until a day, a month or a year"},
	{Group: "Filters", Key: "on", Title: "on:", Detail: "on a day, or during a week, month or year"},
}

// FilterSuggestion is offered under the filter field while something is typed.
// With an empty Value, picking it only puts its key in the field.
type FilterSuggestion struct {
	Group  string `json:"group"`
	Key    string `json:"key"`
	Value  string `json:"value"`
	Shown  string `json:"shown"`
	Title  string `json:"title"`
	Detail string `json:"detail"`
}

// Tag is the filter the suggestion applies.
func (suggestion FilterSuggestion) Tag() FilterTag {
	shown := suggestion.Shown
	if shown == "" {
		shown = suggestion.Value
	}
	return FilterTag{Key: suggestion.Key, Value: suggestion.Value, Shown: shown}
}

// FilterDateHint is the line under date suggestions.
const FilterDateHint = "Try: last week · last month · 2017 · 1 dicembre · before:2026"

// FilterDate is a day, or a whole week, month or year, typed in plain words.
type FilterDate struct {
	First     Date
	AfterLast Date
	// Label is "1 December 2026", "December 2026", "2017" or "the week of 7 December".
	Label    string
	IsPeriod bool
}

var (
	filterTodayWords     = []string{"today", "oggi", "aujourd'hui", "heute", "hoy", "hoje", "vandaag"}
	filterYesterdayWords = []string{"yesterday", "ieri", "hier", "gestern", "ayer", "ontem", "gisteren"}
	thisWeekWords        = []string{"this week", "questa settimana", "cette semaine", "diese woche", "esta semana", "deze week"}
	lastWeekWords        = []string{"last week", "settimana scorsa", "la settimana scorsa", "semaine derniere", "la semaine derniere",
		"letzte woche", "semana pasada", "la semana pasada", "semana passada", "vorige week"}
	thisMonthWords = []string{"this month", "questo mese", "ce mois", "ce mois-ci", "diesen monat", "este mes", "este mes", "deze maand"}
	lastMonthWords = []string{"last month", "mese scorso", "il mese scorso", "mois dernier", "le mois dernier", "letzten monat",
		"mes pasado", "el mes pasado", "mes passado", "vorige maand"}
	thisYearWords = []string{"this year", "quest'anno", "questo anno", "cette annee", "dieses jahr", "este ano", "dit jaar"}
	lastYearWords = []string{"last year", "anno scorso", "l'anno scorso", "annee derniere", "l'annee derniere", "letztes jahr",
		"ano pasado", "el ano pasado", "ano passado", "vorig jaar"}
)

// ReadFilterDate reads a day or a period typed in plain words. A day without a year is the most
// recent one: "1 dec" typed in March is last December.
func ReadFilterDate(typed string, now time.Time) (FilterDate, bool) {
	text := withoutAccents(strings.ToLower(strings.Join(strings.Fields(typed), " ")))
	text = strings.TrimRight(text, ".,")
	today := dateOf(now)
	isOneOf := func(phrases []string) bool {
		for _, phrase := range phrases {
			if text == phrase {
				return true
			}
		}
		return false
	}
	switch {
	case text == "":
		return FilterDate{}, false
	case isOneOf(filterTodayWords):
		return dayFilter(today), true
	case isOneOf(filterYesterdayWords):
		return dayFilter(today.addDays(-1)), true
	case isOneOf(thisWeekWords):
		return weekFilter(today), true
	case isOneOf(lastWeekWords):
		return weekFilter(today.addDays(-7)), true
	case isOneOf(thisMonthWords):
		return monthFilter(today.Year, today.Month), true
	case isOneOf(lastMonthWords):
		last := addMonths(Date{today.Year, today.Month, 1}, -1)
		return monthFilter(last.Year, last.Month), true
	case isOneOf(thisYearWords):
		return yearFilter(today.Year), true
	case isOneOf(lastYearWords):
		return yearFilter(today.Year - 1), true
	}
	if day, ok := parseDate(text); ok {
		return dayFilter(day), true
	}
	words := strings.Fields(strings.NewReplacer("/", " ", "-", " ").Replace(text))
	if len(words) == 1 {
		if year, ok := filterYear(words[0]); ok {
			return yearFilter(year), true
		}
		if month, ok := filterMonth(words[0]); ok {
			year := today.Year
			if time.Month(month) > today.Month {
				year--
			}
			return monthFilter(year, time.Month(month)), true
		}
		return FilterDate{}, false
	}
	if len(words) == 2 {
		if month, ok := filterMonth(words[0]); ok {
			if year, ok := filterYear(words[1]); ok {
				return monthFilter(year, time.Month(month)), true
			}
		}
	}
	return filterDay(words, today)
}

// filterDay reads "1 dec", "1 dicembre 2025", "dec 1", "december 1 2025", "1 12" or "1 12 2025".
func filterDay(words []string, today Date) (FilterDate, bool) {
	if len(words) > 3 {
		return FilterDate{}, false
	}
	dayOfMonth, month := 0, 0
	if day, ok := dayOfMonthWrittenAs(words[0]); ok {
		dayOfMonth = day
		if named, ok := filterMonth(words[1]); ok {
			month = named
		} else if number, err := strconv.Atoi(words[1]); err == nil && number >= 1 && number <= 12 {
			month = number
		}
	} else if named, ok := filterMonth(words[0]); ok {
		month = named
		if day, ok := dayOfMonthWrittenAs(words[1]); ok {
			dayOfMonth = day
		}
	}
	if dayOfMonth == 0 || month == 0 {
		return FilterDate{}, false
	}
	if len(words) == 3 {
		year, ok := filterYear(words[2])
		if !ok {
			return FilterDate{}, false
		}
		day, valid := validDate(year, month, dayOfMonth)
		return dayFilter(day), valid
	}
	day, valid := validDate(today.Year, month, dayOfMonth)
	if valid && today.before(day) {
		day, valid = validDate(today.Year-1, month, dayOfMonth)
	}
	return dayFilter(day), valid
}

func filterYear(word string) (int, bool) {
	year, err := strconv.Atoi(word)
	return year, err == nil && len(word) == 4 && year >= 1970 && year <= 2200
}

// filterMonth knows a month by its name in any language Scritto reads, or by its first three letters or more: "dic", "sett".
func filterMonth(word string) (int, bool) {
	if month, ok := monthNamed(word); ok {
		return month, true
	}
	if len(word) < 3 {
		return 0, false
	}
	found := 0
	for index, names := range monthWords {
		for _, name := range names {
			if strings.HasPrefix(name, word) {
				if found != 0 && found != index+1 {
					return 0, false
				}
				found = index + 1
			}
		}
	}
	return found, found != 0
}

func dayFilter(day Date) FilterDate {
	return FilterDate{First: day, AfterLast: day.addDays(1), Label: fullDayLabel(day)}
}

func weekFilter(day Date) FilterDate {
	monday := day.addDays(-((int(day.weekday()) + 6) % 7))
	return FilterDate{First: monday, AfterLast: monday.addDays(7), Label: "the week of " + fullDayLabel(monday), IsPeriod: true}
}

func monthFilter(year int, month time.Month) FilterDate {
	first := Date{year, month, 1}
	return FilterDate{First: first, AfterLast: addMonths(first, 1), Label: month.String() + " " + strconv.Itoa(year), IsPeriod: true}
}

func yearFilter(year int) FilterDate {
	return FilterDate{First: Date{year, time.January, 1}, AfterLast: Date{year + 1, time.January, 1}, Label: strconv.Itoa(year), IsPeriod: true}
}

func fullDayLabel(day Date) string {
	return strconv.Itoa(day.Day) + " " + day.Month.String() + " " + strconv.Itoa(day.Year)
}

// shortDayLabel is "1 December", with the year only when it isn't this one.
func shortDayLabel(day Date, today Date) string {
	if day.Year == today.Year {
		return strconv.Itoa(day.Day) + " " + day.Month.String()
	}
	return fullDayLabel(day)
}

// receivedRange is when a date tag lets mail be received, in Unix seconds, end excluded.
func receivedRange(tag FilterTag, now time.Time) (start int64, end int64, ok bool) {
	date, found := ReadFilterDate(tag.Value, now)
	if !found {
		return 0, 0, false
	}
	startOf := func(day Date) int64 {
		return time.Date(day.Year, day.Month, day.Day, 0, 0, 0, 0, now.Location()).Unix()
	}
	switch tag.Key {
	case "on":
		return startOf(date.First), startOf(date.AfterLast), true
	case "after":
		return startOf(date.First), 1 << 62, true
	case "before":
		return 0, startOf(date.AfterLast), true
	}
	return 0, 0, false
}

// searchesAllMail: a person or a date looks through all mail, not only what is still in the inbox.
func tagsSearchAllMail(tags []FilterTag) bool {
	for _, tag := range tags {
		switch tag.Key {
		case "from", "to", "before", "after", "on":
			return true
		}
	}
	return false
}

func (query *inboxQuery) addTags(tags []FilterTag, now time.Time) {
	for _, tag := range tags {
		value := strings.ToLower(strings.TrimSpace(tag.Value))
		switch tag.Key {
		case "from":
			if strings.Contains(value, "@") {
				query.add("conversations.id IN (SELECT conversation_id FROM messages WHERE sender_address = ?)", value)
			} else {
				query.add("conversations.id IN (SELECT conversation_id FROM messages WHERE sender_name LIKE ? OR sender_address LIKE ?)",
					"%"+value+"%", "%"+value+"%")
			}
		case "to":
			if strings.Contains(value, "@") {
				query.add("conversations.id IN (SELECT conversation_id FROM messages WHERE instr(recipient_addresses, ?))", " "+value+" ")
			} else {
				query.add("conversations.id IN (SELECT conversation_id FROM messages WHERE recipients LIKE ? OR recipient_addresses LIKE ?)",
					"%"+value+"%", "%"+value+"%")
			}
		case "is":
			switch value {
			case "unread":
				query.add("conversations.unread_count > 0")
			case "read":
				query.add("conversations.unread_count = 0")
			}
		case "has":
			if strings.HasPrefix(value, "attachment") || value == "file" || value == "files" {
				query.add("conversations.has_attachments")
			}
		case "before", "after", "on":
			if start, end, ok := receivedRange(tag, now); ok {
				query.add("conversations.newest_received_at >= ? AND conversations.newest_received_at < ?", start, end)
			}
		}
	}
}

// filterSuggestions are what the typed text could be: a key, a person, a date.
func filterSuggestions(runner sqlRunner, typed string, now time.Time) ([]FilterSuggestion, error) {
	typed = strings.TrimSpace(typed)
	if typed == "" {
		return nil, nil
	}
	today := dateOf(now)
	key, rest, hasKey := strings.Cut(typed, ":")
	key = strings.ToLower(strings.TrimSpace(key))
	rest = strings.TrimSpace(rest)
	var suggestions []FilterSuggestion
	people := func(key string, typedPerson string, limit int) error {
		choices, err := readFilterChoices(runner, typedPerson, now)
		if err != nil {
			return err
		}
		for index, person := range choices.People {
			if index == limit {
				break
			}
			name := person.Name
			if name == "" {
				name = person.EmailAddress
			}
			title := name
			if key == "to" {
				title = "to: " + name
			}
			suggestions = append(suggestions, FilterSuggestion{Group: "People", Key: key, Value: person.EmailAddress, Shown: firstWord(name),
				Title: title, Detail: person.EmailAddress})
		}
		return nil
	}
	dates := func(keys []string, typedDate string) {
		date, ok := ReadFilterDate(typedDate, now)
		if !ok {
			return
		}
		shown := strings.ToLower(strings.Join(strings.Fields(typedDate), " "))
		for _, key := range keys {
			suggestion := FilterSuggestion{Group: "Dates", Key: key, Value: typedDate, Shown: shown}
			switch key {
			case "on":
				suggestion.Shown = date.Label
				suggestion.Title = date.Label
				suggestion.Detail = "on that day"
				if date.IsPeriod {
					suggestion.Detail = "that whole " + periodName(date)
				}
			case "after":
				suggestion.Title = "after:" + shown
				suggestion.Shown = shortDayLabel(date.First, today)
				suggestion.Detail = "since " + suggestion.Shown
			case "before":
				suggestion.Title = "before:" + shown
				suggestion.Shown = shortDayLabel(date.AfterLast.addDays(-1), today)
				suggestion.Detail = "until " + suggestion.Shown
			}
			suggestions = append(suggestions, suggestion)
		}
	}
	if hasKey {
		switch key {
		case "from", "to":
			return suggestions, people(key, rest, 5)
		case "before", "after", "on":
			dates([]string{key}, rest)
			return suggestions, nil
		}
		for _, known := range FilterKeys {
			if known.Key == key && known.Value != "" && strings.HasPrefix(known.Value, strings.ToLower(rest)) {
				suggestions = append(suggestions, known)
			}
		}
		if key == "is" && strings.HasPrefix("read", strings.ToLower(rest)) {
			suggestions = append(suggestions, FilterSuggestion{Group: "Filters", Key: "is", Value: "read", Title: "is:read", Detail: "only read mail"})
		}
		return suggestions, nil
	}
	dates([]string{"on", "after", "before"}, typed)
	if len(suggestions) > 0 {
		return suggestions, nil
	}
	lowered := strings.ToLower(typed)
	for _, known := range FilterKeys {
		if strings.HasPrefix(known.Title, lowered) {
			suggestions = append(suggestions, known)
		}
	}
	if len(typed) >= 2 && !strings.Contains(typed, " ") {
		if err := people("from", typed, 3); err != nil {
			return nil, err
		}
	}
	return suggestions, nil
}

func periodName(date FilterDate) string {
	days := daysBetween(date.First, date.AfterLast)
	switch {
	case days <= 7:
		return "week"
	case days <= 31:
		return "month"
	}
	return "year"
}

func firstWord(name string) string {
	if words := strings.Fields(name); len(words) > 0 && !strings.Contains(words[0], "@") {
		return words[0]
	}
	return name
}
