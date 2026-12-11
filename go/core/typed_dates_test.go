package core

import (
	"testing"
)

func readTyped(t *testing.T, typed string) [3]string {
	when := readTypedWhen(typed, thursdayMorning(t))
	result := [3]string{when.wordsLeft, "", ""}
	if when.day != nil {
		result[1] = when.day.String()
	}
	if when.time != nil {
		result[2] = when.time.String()
	}
	return result
}

func dayOfTyped(t *testing.T, typed string) string  { return readTyped(t, typed)[1] }
func timeOfTyped(t *testing.T, typed string) string { return readTyped(t, typed)[2] }

func TestDaysAndTimesAreTakenOutOfTheWords(t *testing.T) {
	cases := map[string][3]string{
		"call Anna tomorrow 10":            {"call Anna", "2026-12-04", "10:00"},
		"chiamare Anna domani alle 15":     {"chiamare Anna", "2026-12-04", "15:00"},
		"appeler Anne demain à 10h30":      {"appeler Anne", "2026-12-04", "10:30"},
		"Anna anrufen am Freitag um 9 Uhr": {"Anna anrufen", "2026-12-04", "09:00"},
		"llamar a Ana mañana a las 18":     {"llamar a Ana", "2026-12-04", "18:00"},
		"ligar para Ana amanhã às 9":       {"ligar para Ana", "2026-12-04", "09:00"},
		"Anna bellen morgen om 14 uur":     {"Anna bellen", "2026-12-04", "14:00"},
		"buy 2 lemons":                     {"buy 2 lemons", "", ""},
		"buy a 10 pack":                    {"buy a 10 pack", "", ""},
	}
	for typed, want := range cases {
		expectEqual(t, readTyped(t, typed), want)
	}
}

func TestDaysNamedInEachLanguageAreUnderstood(t *testing.T) {
	cases := map[string]string{
		"today": "2026-12-03", "oggi": "2026-12-03", "aujourd'hui": "2026-12-03", "dopodomani": "2026-12-05",
		"the day after tomorrow": "2026-12-05", "pasado mañana": "2026-12-05", "übermorgen": "2026-12-05",
		"fri": "2026-12-04", "lunedì": "2026-12-07", "lunedi": "2026-12-07", "mercredi": "2026-12-09",
		"Donnerstag": "2026-12-10", "sábado": "2026-12-05", "segunda-feira": "2026-12-07", "zondag": "2026-12-06",
		"weekend": "2026-12-05", "nel fine settimana": "2026-12-05",
	}
	for typed, want := range cases {
		if got := dayOfTyped(t, typed); got != want {
			t.Errorf("%s: got %s, want %s", typed, got, want)
		}
	}
}

func TestAmountsCountFromToday(t *testing.T) {
	cases := map[string]string{
		"in 3 days": "2026-12-06", "in a week": "2026-12-10", "in two weeks": "2026-12-17", "in a month": "2027-01-03",
		"tra 3 giorni": "2026-12-06", "fra una settimana": "2026-12-10", "dans deux jours": "2026-12-05",
		"in einer Woche": "2026-12-10", "dentro de 3 días": "2026-12-06", "daqui a 2 semanas": "2026-12-17",
		"over 3 dagen": "2026-12-06", "in 5d": "2026-12-08",
	}
	for typed, want := range cases {
		if got := dayOfTyped(t, typed); got != want {
			t.Errorf("%s: got %s, want %s", typed, got, want)
		}
	}
}

func TestHoursFromNowGiveADayAndATime(t *testing.T) {
	expectEqual(t, readTyped(t, "call back in 2 hours"), [3]string{"call back", "2026-12-03", "12:15"})
	expectEqual(t, readTyped(t, "tra 30 minuti"), [3]string{"", "2026-12-03", "10:45"})
	expectEqual(t, readTyped(t, "in 3h"), [3]string{"", "2026-12-03", "13:15"})
}

func TestNextWeekIsMondayAndNextMonthItsFirstDay(t *testing.T) {
	cases := map[string]string{
		"next week": "2026-12-07", "la prossima settimana": "2026-12-07", "settimana prossima": "2026-12-07",
		"la semaine prochaine": "2026-12-07", "nächste Woche": "2026-12-07", "la semana que viene": "2026-12-07",
		"volgende week": "2026-12-07", "next month": "2027-01-01", "il mese prossimo": "2027-01-01",
		"le mois prochain": "2027-01-01", "nächsten Monat": "2027-01-01", "el próximo mes": "2027-01-01",
		"next friday": "2026-12-04", "venerdì prossimo": "2026-12-04",
	}
	for typed, want := range cases {
		if got := dayOfTyped(t, typed); got != want {
			t.Errorf("%s: got %s, want %s", typed, got, want)
		}
	}
	expectEqual(t, readTyped(t, "pay rent next month"), [3]string{"pay rent", "2027-01-01", ""})
}

func TestDatesWithAMonthNameAreUnderstood(t *testing.T) {
	cases := map[string]string{
		"12 dec": "2026-12-12", "il 24 dicembre": "2026-12-24", "le 1er janvier": "2027-01-01",
		"am 12. Dezember": "2026-12-12", "el 5 de enero": "2027-01-05", "march 3rd": "2027-03-03", "1 dec": "2027-12-01",
	}
	for typed, want := range cases {
		if got := dayOfTyped(t, typed); got != want {
			t.Errorf("%s: got %s, want %s", typed, got, want)
		}
	}
}

func TestTimesAreWrittenInManyWays(t *testing.T) {
	cases := map[string]string{
		"lunch 12:30 friday": "12:30", "gym 7pm": "19:00", "gym 7 pm": "19:00", "alle 10.30": "10:30",
		"alle 3 di pomeriggio": "15:00", "rdv 15h": "15:00", "Treffen 10 Uhr": "10:00",
		"pranzo a mezzogiorno": "12:00", "12am": "00:00", "version 1.5": "",
	}
	for typed, want := range cases {
		if got := timeOfTyped(t, typed); got != want {
			t.Errorf("%s: got %s, want %s", typed, got, want)
		}
	}
}

func TestOnlyTheDayCanBeTakenOut(t *testing.T) {
	words, day := takeTypedDay("call Anna tomorrow 10", thursdayMorning(t))
	expectEqual(t, words, "call Anna 10")
	expectEqual(t, day.String(), "2026-12-04")
	words, day = takeTypedDay("read the manual", thursdayMorning(t))
	expectEqual(t, words, "read the manual")
	expectEqual(t, day == nil, true)
}
