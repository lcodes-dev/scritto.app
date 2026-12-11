package core

// Days and times typed in plain words, in English, Italian, French, German,
// Spanish, Portuguese and Dutch: "tomorrow 10", "domani alle 15",
// "in 3 days", "tra una settimana", "next month", "le 12 décembre",
// "nächsten Freitag um 9 Uhr".

import (
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// ClockTime is a time of day.
type ClockTime struct {
	Hour   int
	Minute int
}

func (clock ClockTime) String() string {
	return twoDigits(clock.Hour) + ":" + twoDigits(clock.Minute)
}

func twoDigits(number int) string {
	if number < 10 {
		return "0" + strconv.Itoa(number)
	}
	return strconv.Itoa(number)
}

type typedWhen struct {
	// wordsLeft are the typed words without the day and time: "call Anna".
	wordsLeft string
	day       *Date
	time      *ClockTime
}

// readTypedWhen takes the day and the time out of the typed words.
func readTypedWhen(typed string, now time.Time) typedWhen {
	words := splitTypedWords(typed)
	foundDay := findDay(words, now)
	var day *Date
	var clock *ClockTime
	if foundDay != nil {
		day = &foundDay.day
		clock = foundDay.time
	}
	var foundTime *foundTimeWords
	if clock == nil {
		foundTime = findTime(words, foundDay)
	}
	var takenOut []int
	if foundDay != nil {
		takenOut = append(takenOut, rangeOf(foundDay.first, foundDay.end)...)
	}
	if foundTime != nil {
		takenOut = append(takenOut, rangeOf(foundTime.first, foundTime.end)...)
		clock = &foundTime.time
	}
	return typedWhen{wordsLeft: words.without(takenOut), day: day, time: clock}
}

// takeTypedDay takes only the day out of the typed words, leaving any time in them.
func takeTypedDay(typed string, now time.Time) (string, *Date) {
	words := splitTypedWords(typed)
	found := findDay(words, now)
	if found == nil {
		return typed, nil
	}
	return words.without(rangeOf(found.first, found.end)), &found.day
}

func rangeOf(first int, end int) []int {
	var positions []int
	for position := first; position < end; position++ {
		positions = append(positions, position)
	}
	return positions
}

// typedWords are the words as written, and lowercased without accents or end
// punctuation for comparing.
type typedWords struct {
	written   []string
	lowercase []string
	plain     []string
}

func splitTypedWords(typed string) typedWords {
	words := typedWords{written: strings.Fields(typed)}
	for _, word := range words.written {
		lowercase := strings.ToLower(strings.TrimRight(word, ",.;!?"))
		words.lowercase = append(words.lowercase, lowercase)
		words.plain = append(words.plain, withoutAccents(lowercase))
	}
	return words
}

// phraseAt is how many words from position spell one of the phrases; the longest wins.
func (words typedWords) phraseAt(position int, phrases []string) int {
	return phraseLengthAt(words.plain, position, phrases)
}

func (words typedWords) writtenPhraseAt(position int, phrases []string) int {
	return phraseLengthAt(words.lowercase, position, phrases)
}

func (words typedWords) without(positions []int) string {
	var kept []string
	for position, word := range words.written {
		if !slices.Contains(positions, position) {
			kept = append(kept, word)
		}
	}
	return strings.Join(kept, " ")
}

func (words typedWords) plainAt(position int) (string, bool) {
	if position < 0 || position >= len(words.plain) {
		return "", false
	}
	return words.plain[position], true
}

func phraseLengthAt(words []string, position int, phrases []string) int {
	longest := 0
	for _, phrase := range phrases {
		phraseWords := strings.Split(phrase, " ")
		if position < 0 || len(phraseWords) > len(words)-position {
			continue
		}
		matches := true
		for offset, word := range phraseWords {
			if words[position+offset] != word {
				matches = false
				break
			}
		}
		if matches {
			longest = max(longest, len(phraseWords))
		}
	}
	return longest
}

var accentReplacer = strings.NewReplacer(
	"à", "a", "á", "a", "â", "a", "ã", "a", "ä", "a",
	"è", "e", "é", "e", "ê", "e", "ë", "e",
	"ì", "i", "í", "i", "î", "i", "ï", "i",
	"ò", "o", "ó", "o", "ô", "o", "õ", "o", "ö", "o",
	"ù", "u", "ú", "u", "û", "u", "ü", "u",
	"ç", "c", "ñ", "n", "’", "'",
)

func withoutAccents(word string) string {
	return accentReplacer.Replace(word)
}

var (
	todayWords            = []string{"today", "oggi", "aujourd'hui", "aujourdhui", "heute", "hoy", "hoje", "vandaag"}
	tomorrowWords         = []string{"tomorrow", "domani", "demain", "morgen", "manana", "amanha"}
	dayAfterTomorrowWords = []string{"day after tomorrow", "the day after tomorrow", "dopodomani", "apres-demain", "apres demain",
		"ubermorgen", "pasado manana", "depois de amanha", "overmorgen"}
	weekendWords = []string{"weekend", "this weekend", "fine settimana", "questo fine settimana", "week-end", "ce week-end",
		"wochenende", "fin de semana", "este fin de semana", "fim de semana", "este fim de semana", "dit weekend"}
	// englishWeekdays may be shortened ("fri", "thurs"); the others are written in full. Monday first.
	englishWeekdays = []string{"monday", "tuesday", "wednesday", "thursday", "friday", "saturday", "sunday"}
	weekdayWords    = [][]string{
		{"lunedi", "lundi", "montag", "lunes", "segunda-feira", "maandag"},
		{"martedi", "mardi", "dienstag", "martes", "terca-feira", "dinsdag"},
		{"mercoledi", "mercredi", "mittwoch", "miercoles", "quarta-feira", "woensdag"},
		{"giovedi", "jeudi", "donnerstag", "jueves", "quinta-feira", "donderdag"},
		{"venerdi", "vendredi", "freitag", "viernes", "sexta-feira", "vrijdag"},
		{"sabato", "samedi", "samstag", "sabado", "zaterdag"},
		{"domenica", "dimanche", "sonntag", "domingo", "zondag"},
	}
	monthWords = [][]string{
		{"january", "jan", "gennaio", "gen", "janvier", "januar", "janner", "enero", "janeiro", "januari"},
		{"february", "feb", "febbraio", "fevrier", "februar", "febrero", "fevereiro", "februari"},
		{"march", "mar", "marzo", "mars", "marz", "marco", "maart"},
		{"april", "apr", "aprile", "avril", "abril"},
		{"may", "maggio", "mai", "mayo", "maio", "mei"},
		{"june", "jun", "giugno", "juin", "juni", "junio", "junho"},
		{"july", "jul", "luglio", "juillet", "juli", "julio", "julho"},
		{"august", "aug", "agosto", "aout", "augustus"},
		{"september", "sep", "sept", "settembre", "septembre", "septiembre", "setembro"},
		{"october", "oct", "ottobre", "octobre", "oktober", "octubre", "outubro"},
		{"november", "nov", "novembre", "noviembre", "novembro"},
		{"december", "dec", "dicembre", "decembre", "dezember", "diciembre", "dezembro"},
	}
	// inWords: "in 3 days", "tra 3 giorni", "dans 3 jours", "in 3 Tagen", "en 3 días", "daqui a 3 dias", "over 3 dagen".
	inWords     = []string{"in", "tra", "fra", "dans", "en", "dentro de", "em", "daqui a", "over"}
	numberWords = [][]string{
		{"a", "an", "one", "un", "una", "uno", "une", "ein", "eine", "einer", "einem", "einen", "um", "uma", "een"},
		{"two", "due", "deux", "zwei", "dos", "dois", "duas", "twee"},
		{"three", "tre", "trois", "drei", "tres", "drie"},
		{"four", "quattro", "quatre", "vier", "cuatro", "quatro"},
		{"five", "cinque", "cinq", "funf", "cinco", "vijf"},
		{"six", "sei", "sechs", "seis", "zes"},
		{"seven", "sette", "sept", "sieben", "siete", "sete", "zeven"},
		{"eight", "otto", "huit", "acht", "ocho", "oito"},
		{"nine", "nove", "neuf", "neun", "nueve", "negen"},
		{"ten", "dieci", "dix", "zehn", "diez", "dez", "tien"},
	}
)

type timeUnit int

const (
	noUnit timeUnit = iota
	minutesUnit
	hoursUnit
	daysUnit
	weeksUnit
	monthsUnit
)

var unitWords = map[timeUnit][]string{
	minutesUnit: {"min", "mins", "minute", "minutes", "minuto", "minuti", "minuten", "minutos"},
	hoursUnit:   {"h", "hour", "hours", "ora", "ore", "heure", "heures", "stunde", "stunden", "hora", "horas", "uur", "uren"},
	daysUnit:    {"d", "day", "days", "giorno", "giorni", "jour", "jours", "tag", "tage", "tagen", "dia", "dias", "dag", "dagen"},
	weeksUnit: {"w", "week", "weeks", "settimana", "settimane", "semaine", "semaines", "woche", "wochen", "semana", "semanas",
		"weken"},
	monthsUnit: {"month", "months", "mese", "mesi", "mois", "monat", "monate", "monaten", "mes", "meses", "maand", "maanden"},
}

var (
	// nextBefore: "next week", "la prossima settimana", "nächsten Monat", "volgende vrijdag".
	nextBefore = []string{"next", "prossimo", "prossima", "prochain", "prochaine", "nachste", "nachsten", "nachster", "kommende",
		"kommenden", "proximo", "proxima", "volgende", "volgend", "komende"}
	// nextAfter: "settimana prossima", "la semaine prochaine", "el mes que viene", "a semana que vem".
	nextAfter = []string{"prossimo", "prossima", "prochain", "prochaine", "que viene", "que vem", "proximo", "proxima"}
	// beforeADay are words in front of a day that go with it: "on Friday", "il 12 dicembre", "am Montag".
	beforeADay = []string{"on", "the", "by", "il", "lo", "la", "le", "el", "nel", "nella", "entro", "per", "am", "op", "na"}
)

type foundDayWords struct {
	first, end int
	day        Date
	// time is set when the words name a moment, like "in 2 hours".
	time *ClockTime
}

func findDay(words typedWords, now time.Time) *foundDayWords {
	for position := range words.written {
		length, day, clock, found := dayAt(words, position, now)
		if !found {
			continue
		}
		first := position
		if position > 0 && words.phraseAt(position-1, beforeADay) > 0 {
			first = position - 1
		}
		return &foundDayWords{first: first, end: position + length, day: day, time: clock}
	}
	return nil
}

// dayAt: how many words from position name a day, the day, and a time when they name a moment.
func dayAt(words typedWords, position int, now time.Time) (int, Date, *ClockTime, bool) {
	today := dateOf(now)
	if length, day, clock, found := amountFromNowAt(words, position, now); found {
		return length, day, clock, true
	}
	if length, day, found := nextPeriodAt(words, position, today); found {
		return length, day, nil, true
	}
	if length := words.phraseAt(position, dayAfterTomorrowWords); length > 0 {
		return length, today.addDays(2), nil, true
	}
	if length := words.phraseAt(position, todayWords); length > 0 {
		return length, today, nil, true
	}
	if length := words.phraseAt(position, tomorrowWords); length > 0 {
		return length, today.addDays(1), nil, true
	}
	if length := words.phraseAt(position, weekendWords); length > 0 {
		return length, nextWeekday(today, 5), nil, true
	}
	if weekday, found := weekdayNamed(words.plain[position]); found {
		return 1, nextWeekday(today, weekday), nil, true
	}
	length, day, found := dayAndMonthAt(words, position, today)
	return length, day, nil, found
}

func amountFromNowAt(words typedWords, position int, now time.Time) (int, Date, *ClockTime, bool) {
	inLength := words.phraseAt(position, inWords)
	if inLength == 0 {
		return 0, Date{}, nil, false
	}
	amountPosition := position + inLength
	amountWord, found := words.plainAt(amountPosition)
	if !found {
		return 0, Date{}, nil, false
	}
	amount, isAmount := amountWrittenAs(amountWord)
	unitWord, hasUnitWord := words.plainAt(amountPosition + 1)
	var unit timeUnit
	var length int
	if isAmount && hasUnitWord && unitNamed(unitWord) != noUnit {
		unit, length = unitNamed(unitWord), inLength+2
	} else {
		digits := strings.TrimRightFunc(amountWord, unicode.IsLetter)
		unit = unitNamed(amountWord[len(digits):])
		number, err := strconv.Atoi(digits)
		if unit == noUnit || err != nil {
			return 0, Date{}, nil, false
		}
		amount, length = number, inLength+1
	}
	today := dateOf(now)
	switch unit {
	case minutesUnit, hoursUnit:
		span := time.Duration(amount) * time.Minute
		if unit == hoursUnit {
			span = time.Duration(amount) * time.Hour
		}
		moment := now.Add(span)
		return length, dateOf(moment), &ClockTime{moment.Hour(), moment.Minute()}, true
	case daysUnit:
		return length, today.addDays(amount), nil, true
	case weeksUnit:
		return length, today.addDays(amount * 7), nil, true
	}
	return length, addMonths(today, amount), nil, true
}

// addMonths keeps the day of the month, or the month's last day when it is shorter.
func addMonths(date Date, months int) Date {
	monthStart := dateOf(time.Date(date.Year, date.Month+time.Month(months), 1, 0, 0, 0, 0, time.UTC))
	monthStart.Day = min(date.Day, lengthOfMonth(monthStart))
	return monthStart
}

func amountWrittenAs(word string) (int, bool) {
	if amount, err := strconv.Atoi(word); err == nil {
		return amount, amount >= 1 && amount <= 999
	}
	for index, spellings := range numberWords {
		if slices.Contains(spellings, word) {
			return index + 1, true
		}
	}
	return 0, false
}

func unitNamed(word string) timeUnit {
	for unit, names := range unitWords {
		if slices.Contains(names, word) {
			return unit
		}
	}
	return noUnit
}

// nextPeriodAt: "next week" is next Monday, "next month" the first of next
// month, "next Friday" the coming Friday.
func nextPeriodAt(words typedWords, position int, today Date) (int, Date, bool) {
	periodPosition, lengthWithoutPeriod := position, 0
	if length := words.phraseAt(position, nextBefore); length > 0 {
		periodPosition, lengthWithoutPeriod = position+length, length
	}
	periodWord, found := words.plainAt(periodPosition)
	if !found {
		return 0, Date{}, false
	}
	var day Date
	if weekday, isWeekday := weekdayNamed(periodWord); isWeekday {
		day = nextWeekday(today, weekday)
	} else {
		switch unitNamed(periodWord) {
		case weeksUnit:
			day = nextWeekday(today, 0)
		case monthsUnit:
			day = dateOf(time.Date(today.Year, today.Month+1, 1, 0, 0, 0, 0, time.UTC))
		default:
			return 0, Date{}, false
		}
	}
	if lengthWithoutPeriod > 0 {
		return lengthWithoutPeriod + 1, day, true
	}
	nextAfterLength := words.phraseAt(periodPosition+1, nextAfter)
	if nextAfterLength == 0 {
		return 0, Date{}, false
	}
	return 1 + nextAfterLength, day, true
}

// weekdayNamed: 0 for Monday.
func weekdayNamed(word string) (int, bool) {
	for index, name := range englishWeekdays {
		if len(word) >= 3 && strings.HasPrefix(name, word) {
			return index, true
		}
	}
	for index, names := range weekdayWords {
		if slices.Contains(names, word) {
			return index, true
		}
	}
	return 0, false
}

// nextWeekday is the first such weekday after today.
func nextWeekday(today Date, weekday int) Date {
	daysAhead := ((weekday-mondayZeroOffset(today.weekday())+6)%7+7)%7 + 1
	return today.addDays(daysAhead)
}

// dayAndMonthAt reads "12 dec", "12 dicembre", "12. Dezember", "12 de diciembre",
// "dec 12", "1st of may", "1er mai". A day already past this year is next year's.
func dayAndMonthAt(words typedWords, position int, today Date) (int, Date, bool) {
	var dayOfMonth, month, length int
	if day, found := dayOfMonthWrittenAs(words.plain[position]); found {
		between := words.phraseAt(position+1, []string{"de", "of"})
		monthWord, found := words.plainAt(position + 1 + between)
		if !found {
			return 0, Date{}, false
		}
		if month, found = monthNamed(monthWord); !found {
			return 0, Date{}, false
		}
		dayOfMonth, length = day, 2+between
	} else {
		var found bool
		if month, found = monthNamed(words.plain[position]); !found {
			return 0, Date{}, false
		}
		dayWord, found := words.plainAt(position + 1)
		if !found {
			return 0, Date{}, false
		}
		if dayOfMonth, found = dayOfMonthWrittenAs(dayWord); !found {
			return 0, Date{}, false
		}
		length = 2
	}
	thisYear, found := validDate(today.Year, month, dayOfMonth)
	if found && !thisYear.before(today) {
		return length, thisYear, true
	}
	nextYear, found := validDate(today.Year+1, month, dayOfMonth)
	return length, nextYear, found
}

func validDate(year int, month int, day int) (Date, bool) {
	date := Date{year, time.Month(month), day}
	return date, month >= 1 && month <= 12 && day >= 1 && day <= lengthOfMonth(Date{year, time.Month(month), 1})
}

func dayOfMonthWrittenAs(word string) (int, bool) {
	digits := word
	for _, ending := range []string{"st", "nd", "rd", "th", "er"} {
		if without, found := strings.CutSuffix(word, ending); found {
			digits = without
			break
		}
	}
	day, err := strconv.Atoi(digits)
	return day, err == nil && day >= 1 && day <= 31 && !strings.HasPrefix(digits, "+")
}

func monthNamed(word string) (int, bool) {
	for index, names := range monthWords {
		if slices.Contains(names, word) {
			return index + 1, true
		}
	}
	return 0, false
}

var (
	// atWords: "at 15", "alle 15", "à 10h", "um 9 Uhr", "a las 10", "às 10", "om 10 uur".
	atWords        = []string{"at", "@", "alle", "alle ore", "ore", "verso le", "à", "um", "a las", "a la", "às", "om"}
	hourWordsAfter = []string{"uhr", "uur", "h", "o'clock", "heures", "heure"}
	afternoonAfter = []string{"pm", "p.m", "di pomeriggio", "del pomeriggio", "di sera", "della sera", "de l'apres-midi", "du soir",
		"de la tarde", "de la noche", "da tarde", "da noite", "nachmittags", "abends", "'s middags", "'s avonds"}
	morningAfter = []string{"am", "a.m", "di mattina", "del mattino", "della mattina", "du matin", "de la manana", "da manha", "morgens",
		"'s ochtends"}
	noonWords     = []string{"noon", "a mezzogiorno", "midday", "mezzogiorno", "midi", "mittag", "mediodia", "meio-dia"}
	midnightWords = []string{"midnight", "a mezzanotte", "mezzanotte", "minuit", "mitternacht", "medianoche", "meia-noite", "middernacht"}
)

type foundTimeWords struct {
	first, end int
	time       ClockTime
}

// findTime: a time written with a colon, "h", "am" or "pm" counts anywhere;
// a bare hour only after a word like "at" or right after the day ("tomorrow 10").
func findTime(words typedWords, foundDay *foundDayWords) *foundTimeWords {
	isInTheDay := func(position int) bool {
		return foundDay != nil && position >= foundDay.first && position < foundDay.end
	}
	for position := range words.written {
		if isInTheDay(position) {
			continue
		}
		atLength := words.writtenPhraseAt(position, atWords)
		timePosition := position + atLength
		if isInTheDay(timePosition) {
			continue
		}
		if length := words.phraseAt(timePosition, noonWords); length > 0 {
			return &foundTimeWords{position, timePosition + length, ClockTime{12, 0}}
		}
		if length := words.phraseAt(timePosition, midnightWords); length > 0 {
			return &foundTimeWords{position, timePosition + length, ClockTime{0, 0}}
		}
		timeWord, found := words.plainAt(timePosition)
		if !found {
			continue
		}
		followsTheDay := foundDay != nil && foundDay.end == timePosition
		hour, minute, writtenAsATime, found := hourAndMinuteWrittenAs(timeWord)
		if !found {
			continue
		}
		after := timePosition + 1
		hourWordLength := words.phraseAt(after, hourWordsAfter)
		afternoonLength := words.phraseAt(after+hourWordLength, afternoonAfter)
		morningLength := words.phraseAt(after+hourWordLength, morningAfter)
		partOfDayLength := afternoonLength
		if partOfDayLength == 0 {
			partOfDayLength = morningLength
		}
		isATime := writtenAsATime || atLength > 0 || followsTheDay || hourWordLength > 0 || partOfDayLength > 0
		if !isATime {
			continue
		}
		isAfternoon := afternoonLength > 0 || strings.HasSuffix(timeWord, "pm")
		isMorning := morningLength > 0 || strings.HasSuffix(timeWord, "am")
		switch {
		case hour == 12 && isMorning:
			hour = 0
		case isAfternoon && hour < 12:
			hour += 12
		}
		return &foundTimeWords{position, after + hourWordLength + partOfDayLength, ClockTime{hour, minute}}
	}
	return nil
}

// hourAndMinuteWrittenAs reads "10", "10:30", "10.30", "3pm", "11:15am", "10h",
// "10h30"; and whether it could only be a time.
func hourAndMinuteWrittenAs(word string) (int, int, bool, bool) {
	digits := word
	hasPartOfDay := false
	if without, found := strings.CutSuffix(word, "pm"); found {
		digits, hasPartOfDay = without, true
	} else if without, found := strings.CutSuffix(word, "am"); found {
		digits, hasPartOfDay = without, true
	}
	var hourText, minuteText string
	separated := false
	for _, separator := range []string{":", "h", "."} {
		if before, after, found := strings.Cut(digits, separator); found {
			hourText, minuteText, separated = before, after, true
			break
		}
	}
	hour, minute := 0, 0
	var err error
	switch {
	case separated && minuteText == "":
		hour, err = parseSmallNumber(hourText)
	case separated && len(minuteText) == 2:
		if hour, err = parseSmallNumber(hourText); err == nil {
			minute, err = parseSmallNumber(minuteText)
		}
	case separated:
		return 0, 0, false, false
	default:
		hour, err = parseSmallNumber(digits)
	}
	if err != nil {
		return 0, 0, false, false
	}
	writtenAsATime := hasPartOfDay || strings.Contains(digits, ":") || strings.Contains(digits, "h")
	return hour, minute, writtenAsATime, hour >= 0 && hour <= 23 && minute >= 0 && minute <= 59
}

// parseSmallNumber reads digits as Rust's i8 parse does: an optional sign, at most 127.
func parseSmallNumber(text string) (int, error) {
	number, err := strconv.ParseInt(text, 10, 8)
	return int(number), err
}
