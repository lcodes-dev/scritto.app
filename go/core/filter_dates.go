package core

// Days and periods typed to filter mail, which look back in time: "1 dic", "12/11", "last week",
// "il mese scorso", "3 days ago", "lunedì", "march 2024", "2017". In English, Italian, French,
// German, Spanish, Portuguese and Dutch, with the words the to-do parser reads days in.

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// FilterDate is a day, or a whole week, month or year.
type FilterDate struct {
	First     Date
	AfterLast Date
	// Label is "1 December 2026", "December 2026", "2017" or "the week of 7 December 2026".
	Label    string
	IsPeriod bool
}

type period int

const (
	noPeriod period = iota
	weekPeriod
	monthPeriod
	yearPeriod
)

var (
	yesterdayWords      = []string{"yesterday", "ieri", "hier", "gestern", "ayer", "ontem", "gisteren"}
	dayBeforeYesterday  = []string{"day before yesterday", "the day before yesterday", "l'altro ieri", "altro ieri", "l'altroieri", "ieri l'altro", "avant-hier", "avant hier", "vorgestern", "anteayer", "antier", "anteontem", "eergisteren"}
	thisWords           = []string{"this", "questa", "questo", "quest'", "cette", "ce", "cet", "diese", "diesen", "dieses", "dieser", "este", "esta", "deze", "dit"}
	lastBeforeWords     = []string{"last", "past", "previous", "the last", "scorsa", "scorso", "la scorsa", "lo scorso", "dernier", "derniere", "letzte", "letzten", "letztes", "letzter", "vergangene", "vergangenen", "vergangenes", "vorige", "vorigen", "voriges", "pasada", "pasado", "passada", "passado", "afgelopen", "vorig"}
	lastAfterWords      = []string{"scorsa", "scorso", "passata", "passato", "derniere", "dernier", "pasada", "pasado", "passada", "passado", "anterior"}
	agoBeforeWords      = []string{"il y a", "vor", "hace", "ha", "faz"}
	agoAfterWords       = []string{"ago", "fa", "geleden", "atras"}
	yearWords           = []string{"year", "years", "anno", "anni", "an", "ans", "annee", "annees", "jahr", "jahre", "jahren", "ano", "anos", "jaar", "jaren"}
	fillerWords         = []string{"on", "the", "of", "il", "lo", "la", "le", "l'", "dell'", "nell'", "all'", "d'", "el", "de", "del", "di", "am", "den", "op", "em", "no", "na", "in", "nel", "nella", "a", "o", "os"}
	numericMonth        = regexp.MustCompile(`^(\d{1,2})[/.\-](\d{4})$`)
	numericDate         = regexp.MustCompile(`^(\d{1,4})[/.\-](\d{1,2})(?:[/.\-](\d{2,4}))?$`)
	ordinalAfterNumber  = regexp.MustCompile(`^(\d{1,2})(st|nd|rd|th|er|re|e|eme|o|a|°|º|\.)?$`)
	italianAbbreviation = map[string]int{"gen": 1, "feb": 2, "mar": 3, "apr": 4, "mag": 5, "giu": 6, "lug": 7, "ago": 8, "set": 9, "ott": 10, "nov": 11, "dic": 12}
	otherAbbreviation   = map[string]int{"janv": 1, "fev": 2, "fevr": 2, "avr": 4, "juil": 7, "jan": 1, "jän": 1, "jaen": 1, "mrz": 3, "mär": 3, "okt": 10, "dez": 12, "ene": 1, "abr": 4, "fev.": 2, "out": 10, "mrt": 3, "sept": 9}
)

// ReadFilterDate reads a day or a period. A date without a year is the most recent one: "1 dec"
// typed in March is last December, and "monday" is the latest Monday, today included.
func ReadFilterDate(typed string, now time.Time) (FilterDate, bool) {
	words := filterWords(typed)
	today := dateOf(now)
	if len(words) == 0 {
		return FilterDate{}, false
	}
	text := strings.Join(words, " ")
	textWithoutFillers := strings.Join(withoutFillers(words), " ")
	is := func(phrases []string) bool {
		return slices.Contains(phrases, text) || slices.Contains(phrases, textWithoutFillers)
	}
	switch {
	case is(todayWords):
		return dayFilter(today), true
	case is(yesterdayWords):
		return dayFilter(today.addDays(-1)), true
	case is(dayBeforeYesterday):
		return dayFilter(today.addDays(-2)), true
	case is(tomorrowWords):
		return dayFilter(today.addDays(1)), true
	}
	if date, ok := numericFilterDate(text, today); ok {
		return date, true
	}
	if date, ok := relativeFilterPeriod(words, today); ok {
		return date, true
	}
	if date, ok := agoFilterDate(words, today); ok {
		return date, true
	}
	if date, ok := weekdayFilterDate(words, today); ok {
		return date, true
	}
	return writtenFilterDate(words, today)
}

// filterWords are the typed words in lower case without accents, dots or fillers like "the" and "il".
func filterWords(typed string) []string {
	text := withoutAccents(strings.ToLower(typed))
	text = strings.NewReplacer(",", " ", "’", "'", "°", "", "º", "").Replace(text)
	var words []string
	for _, word := range strings.Fields(text) {
		for _, elided := range []string{"l'", "dell'", "nell'", "all'", "d'"} {
			if rest, found := strings.CutPrefix(word, elided); found && rest != "" {
				words = append(words, elided)
				word = rest
			}
		}
		if !numericDate.MatchString(word) && !numericMonth.MatchString(word) {
			word = strings.TrimRight(word, ".")
		}
		if word != "" {
			words = append(words, word)
		}
	}
	return words
}

func withoutFillers(words []string) []string {
	return slices.DeleteFunc(slices.Clone(words), func(word string) bool { return slices.Contains(fillerWords, word) })
}

// numericFilterDate reads 2026-12-01, 1/12, 1.12.2026, 01-12-26. The day comes first, as in
// Europe, unless that can't be: 12/25 is 25 December.
func numericFilterDate(text string, today Date) (FilterDate, bool) {
	if year, ok := filterYear(text); ok {
		return yearFilter(year), true
	}
	if parts := numericMonth.FindStringSubmatch(text); parts != nil {
		month, _ := strconv.Atoi(parts[1])
		year, _ := strconv.Atoi(parts[2])
		if month >= 1 && month <= 12 {
			return monthFilter(year, time.Month(month)), true
		}
		return FilterDate{}, false
	}
	parts := numericDate.FindStringSubmatch(text)
	if parts == nil {
		return FilterDate{}, false
	}
	first, _ := strconv.Atoi(parts[1])
	second, _ := strconv.Atoi(parts[2])
	if len(parts[1]) == 4 {
		day := 1
		if parts[3] != "" {
			day, _ = strconv.Atoi(parts[3])
		} else {
			if date, ok := validDate(first, second, 1); ok {
				return monthFilter(date.Year, date.Month), true
			}
			return FilterDate{}, false
		}
		date, ok := validDate(first, second, day)
		return dayFilter(date), ok
	}
	day, month := first, second
	if month > 12 && day <= 12 {
		day, month = month, day
	}
	if parts[3] == "" {
		return mostRecentDay(day, month, today)
	}
	year, _ := strconv.Atoi(parts[3])
	if len(parts[3]) == 2 {
		year += 2000
		if year > today.Year {
			year -= 100
		}
	}
	date, ok := validDate(year, month, day)
	return dayFilter(date), ok
}

func mostRecentDay(dayOfMonth int, month int, today Date) (FilterDate, bool) {
	date, ok := validDate(today.Year, month, dayOfMonth)
	if !ok || today.before(date) {
		date, ok = validDate(today.Year-1, month, dayOfMonth)
	}
	return dayFilter(date), ok
}

// relativeFilterPeriod reads "this week", "last month", "settimana scorsa", "letztes Jahr", "next month".
func relativeFilterPeriod(words []string, today Date) (FilterDate, bool) {
	words = withoutFillers(words)
	if len(words) < 2 {
		if len(words) == 1 {
			if found := periodNamed(words[0]); found != noPeriod {
				return periodFilter(found, today, 0), true
			}
		}
		return FilterDate{}, false
	}
	text := strings.Join(words, " ")
	for _, shape := range []struct {
		before, after []string
		steps         int
	}{
		{thisWords, nil, 0},
		{lastBeforeWords, nil, -1},
		{nil, lastAfterWords, -1},
		{nextBefore, nil, 1},
		{nil, nextAfter, 1},
	} {
		for _, word := range shape.before {
			if rest, found := strings.CutPrefix(text, word+" "); found {
				if found := periodNamed(rest); found != noPeriod {
					return periodFilter(found, today, shape.steps), true
				}
			}
			if rest, found := strings.CutPrefix(text, word); found && strings.HasSuffix(word, "'") {
				if found := periodNamed(rest); found != noPeriod {
					return periodFilter(found, today, shape.steps), true
				}
			}
		}
		for _, word := range shape.after {
			if rest, found := strings.CutSuffix(text, " "+word); found {
				if found := periodNamed(rest); found != noPeriod {
					return periodFilter(found, today, shape.steps), true
				}
			}
		}
	}
	return FilterDate{}, false
}

func periodNamed(word string) period {
	word = strings.TrimPrefix(word, "quest'")
	switch {
	case slices.Contains(unitWords[weeksUnit], word) && word != "w":
		return weekPeriod
	case slices.Contains(unitWords[monthsUnit], word):
		return monthPeriod
	case slices.Contains(yearWords, word):
		return yearPeriod
	case word == "anno" || word == "settimana" || word == "mese":
		return noPeriod
	}
	return noPeriod
}

func periodFilter(found period, today Date, steps int) FilterDate {
	switch found {
	case weekPeriod:
		return weekFilter(today.addDays(7 * steps))
	case monthPeriod:
		month := addMonths(Date{today.Year, today.Month, 1}, steps)
		return monthFilter(month.Year, month.Month)
	}
	return yearFilter(today.Year + steps)
}

// agoFilterDate reads "3 days ago", "2 settimane fa", "il y a 3 jours", "vor 2 Wochen", "hace un mes":
// the day that long ago.
func agoFilterDate(words []string, today Date) (FilterDate, bool) {
	text := strings.Join(words, " ")
	amountAndUnit := ""
	for _, word := range agoAfterWords {
		if rest, found := strings.CutSuffix(text, " "+word); found {
			amountAndUnit = rest
		}
	}
	for _, word := range agoBeforeWords {
		if rest, found := strings.CutPrefix(text, word+" "); found {
			amountAndUnit = rest
		}
	}
	parts := strings.Fields(amountAndUnit)
	if len(parts) != 2 {
		return FilterDate{}, false
	}
	amount, ok := amountWrittenAs(parts[0])
	if !ok {
		return FilterDate{}, false
	}
	switch {
	case unitNamed(parts[1]) == daysUnit:
		return dayFilter(today.addDays(-amount)), true
	case unitNamed(parts[1]) == weeksUnit:
		return dayFilter(today.addDays(-7 * amount)), true
	case unitNamed(parts[1]) == monthsUnit:
		return dayFilter(addMonths(today, -amount)), true
	case slices.Contains(yearWords, parts[1]):
		return dayFilter(addMonths(today, -12*amount)), true
	}
	return FilterDate{}, false
}

// weekdayFilterDate reads "monday", "lunedì", "last friday", "venerdì scorso": the latest one.
func weekdayFilterDate(words []string, today Date) (FilterDate, bool) {
	words = withoutFillers(words)
	before := false
	if len(words) == 2 {
		switch {
		case slices.Contains(lastBeforeWords, words[0]):
			words, before = words[1:], true
		case slices.Contains(lastAfterWords, words[1]):
			words, before = words[:1], true
		}
	}
	if len(words) != 1 {
		return FilterDate{}, false
	}
	weekday, found := weekdayNamed(words[0])
	if !found {
		return FilterDate{}, false
	}
	back := (mondayZeroOffset(today.weekday()) - weekday + 7) % 7
	if back == 0 && before {
		back = 7
	}
	return dayFilter(today.addDays(-back)), true
}

// writtenFilterDate reads a day and a month in either order, with or without a year,
// a month with a year, or a month alone: "1 dic", "1st of December 2025", "dec 1", "1er décembre",
// "1. Dezember", "marzo 2024", "march".
func writtenFilterDate(words []string, today Date) (FilterDate, bool) {
	words = withoutFillers(words)
	if len(words) > 0 {
		if _, isWeekday := weekdayNamed(words[0]); isWeekday && len(words) > 1 {
			words = words[1:]
		}
	}
	dayOfMonth, month, year := 0, 0, 0
	for _, word := range words {
		if number, ok := filterYear(word); ok && year == 0 {
			year = number
			continue
		}
		if named, ok := filterMonth(word); ok && month == 0 {
			month = named
			continue
		}
		if parts := ordinalAfterNumber.FindStringSubmatch(word); parts != nil && dayOfMonth == 0 {
			dayOfMonth, _ = strconv.Atoi(parts[1])
			continue
		}
		return FilterDate{}, false
	}
	switch {
	case month == 0 && year != 0 && dayOfMonth == 0:
		return yearFilter(year), true
	case month == 0:
		return FilterDate{}, false
	case dayOfMonth == 0 && year != 0:
		return monthFilter(year, time.Month(month)), true
	case dayOfMonth == 0:
		year = today.Year
		if time.Month(month) > today.Month {
			year--
		}
		return monthFilter(year, time.Month(month)), true
	case year == 0:
		return mostRecentDay(dayOfMonth, month, today)
	}
	date, ok := validDate(year, month, dayOfMonth)
	return dayFilter(date), ok
}

func filterYear(word string) (int, bool) {
	year, err := strconv.Atoi(word)
	return year, err == nil && len(word) == 4 && year >= 1970 && year <= 2200
}

// filterMonth knows a month by its name in any language Scritto reads, a common short form,
// or its first three letters or more when only one month starts so: "dic", "sett", "dece".
func filterMonth(word string) (int, bool) {
	if month, ok := monthNamed(word); ok {
		return month, true
	}
	if month, ok := italianAbbreviation[word]; ok {
		return month, true
	}
	if month, ok := otherAbbreviation[word]; ok {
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
	monday := day.addDays(-mondayZeroOffset(day.weekday()))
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

// dateExamples are offered while a date is being typed and doesn't read as one yet: "last w" → "last week".
var dateExamples = []string{"today", "yesterday", "this week", "last week", "this month", "last month", "this year", "last year",
	"oggi", "ieri", "questa settimana", "settimana scorsa", "questo mese", "mese scorso", "quest'anno", "anno scorso"}

func dateExamplesStartingWith(typed string) []string {
	typed = strings.Join(filterWords(typed), " ")
	if len(typed) < 2 {
		return nil
	}
	var found []string
	for _, example := range dateExamples {
		if strings.HasPrefix(example, typed) && example != typed {
			found = append(found, example)
		}
	}
	return found
}
