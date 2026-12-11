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
					suggestion.Detail = rangeLabel(date, today)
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
			for _, example := range dateExamplesStartingWith(rest) {
				dates([]string{key}, example)
			}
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
	for index, example := range dateExamplesStartingWith(typed) {
		if index < 2 {
			dates([]string{"on"}, example)
		}
	}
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

// rangeLabel is "30 Nov – 6 Dec 2026" for a week, "1 – 31 Dec 2026" for a month, "1 Jan – 31 Dec 2017" for a year.
func rangeLabel(date FilterDate, today Date) string {
	last := date.AfterLast.addDays(-1)
	short := func(day Date) string { return strconv.Itoa(day.Day) + " " + day.Month.String()[:3] }
	first := short(date.First)
	if date.First.Month == last.Month && date.First.Year == last.Year {
		first = strconv.Itoa(date.First.Day)
	} else if date.First.Year != last.Year {
		first += " " + strconv.Itoa(date.First.Year)
	}
	return first + " – " + short(last) + " " + strconv.Itoa(last.Year)
}

func firstWord(name string) string {
	if words := strings.Fields(name); len(words) > 0 && !strings.Contains(words[0], "@") {
		return words[0]
	}
	return name
}
