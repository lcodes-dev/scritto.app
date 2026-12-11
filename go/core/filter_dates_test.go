package core

import (
	"testing"
	"time"
)

// Today is Friday 11 December 2026. Each case is the first day and the day after the last.
func TestReadFilterDate(t *testing.T) {
	now := time.Date(2026, time.December, 11, 16, 0, 0, 0, time.UTC)
	days := func(first, afterLast string) [2]string { return [2]string{first, afterLast} }
	day := func(first string) [2]string {
		date, _ := time.Parse(time.DateOnly, first)
		return days(first, date.AddDate(0, 0, 1).Format(time.DateOnly))
	}
	december1, november30, december25 := day("2026-12-01"), day("2026-11-30"), day("2025-12-25")
	thisWeek, lastWeek, nextWeek := days("2026-12-07", "2026-12-14"), days("2026-11-30", "2026-12-07"), days("2026-12-14", "2026-12-21")
	thisMonth, lastMonth, nextMonth := days("2026-12-01", "2027-01-01"), days("2026-11-01", "2026-12-01"), days("2027-01-01", "2027-02-01")
	thisYear, lastYear := days("2026-01-01", "2027-01-01"), days("2025-01-01", "2026-01-01")
	march2024 := days("2024-03-01", "2024-04-01")
	cases := map[string][2]string{
		// a day and a month, in both orders, abbreviated, with dots, ordinals and capitals
		"1 dec": december1, "1 Dec": december1, "1 dec.": december1, "dec 1": december1, "Dec. 1": december1, "december 1st": december1,
		"1st december": december1, "1st of December": december1, "the 1st of december": december1, "December 1, 2026": december1,
		"1 dic": december1, "1 dicembre": december1, "1° dicembre": december1, "1 Dicembre 2026": december1, "il 1 dicembre": december1,
		"1 déc": december1, "1 décembre": december1, "1er décembre": december1, "le 1er décembre 2026": december1, "1 déc.": december1,
		"1. Dezember": december1, "1 dez": december1, "1. Dez. 2026": december1, "am 1. Dezember": december1,
		"1 de diciembre": december1, "1 dic. 2026": december1, "1º de diciembre": december1, "diciembre 1": december1,
		"1 de dezembro": december1, "1 dez 2026": december1, "1 december": december1, "1 dec 2026": december1,
		"30 nov": november30, "30 novembre": november30, "30. November": november30, "30 de noviembre": november30,
		"25 dec": december25, "25 dicembre": december25, "25/12": december25, "25.12": december25, "12/25": december25,
		"29 feb 2024": day("2024-02-29"), "3 marzo 2024": day("2024-03-03"), "15 août 2025": day("2025-08-15"),
		"15 agosto": day("2026-08-15"), "1 sett": day("2026-09-01"), "1 sep": day("2026-09-01"), "1 sept.": day("2026-09-01"),
		"1 janv. 2026": day("2026-01-01"), "1 gen": day("2026-01-01"), "1 jan": day("2026-01-01"), "1 Jänner 2026": day("2026-01-01"),
		"1 März": day("2026-03-01"), "1 mrt": day("2026-03-01"), "1 okt": day("2026-10-01"), "1 ott": day("2026-10-01"),
		"1 out": day("2026-10-01"), "1 mag": day("2026-05-01"), "1 mei": day("2026-05-01"), "1 juil": day("2026-07-01"),
		// numbers
		"1/12": december1, "01/12": december1, "1.12.2026": december1, "01.12.2026": december1, "1-12-2026": december1,
		"2026-12-01": december1, "2026/12/01": december1, "1/12/26": december1, "11/12": day("2026-12-11"),
		"2026-12": thisMonth, "2024-03": march2024,
		// months and years
		"march 2024": march2024, "marzo 2024": march2024, "mars 2024": march2024, "März 2024": march2024, "marzo de 2024": march2024,
		"mar 2024": march2024, "03/2024": march2024, "december": thisMonth, "dicembre": thisMonth, "march": days("2026-03-01", "2026-04-01"),
		"2017": days("2017-01-01", "2018-01-01"), "2026": thisYear,
		// words for days
		"today": day("2026-12-11"), "Oggi": day("2026-12-11"), "aujourd'hui": day("2026-12-11"), "heute": day("2026-12-11"),
		"yesterday": day("2026-12-10"), "ieri": day("2026-12-10"), "hier": day("2026-12-10"), "gestern": day("2026-12-10"),
		"ayer": day("2026-12-10"), "ontem": day("2026-12-10"), "gisteren": day("2026-12-10"),
		"l'altro ieri": day("2026-12-09"), "avant-hier": day("2026-12-09"), "vorgestern": day("2026-12-09"), "anteayer": day("2026-12-09"),
		// weekdays are the latest one
		"monday": day("2026-12-07"), "mon": day("2026-12-07"), "lunedì": day("2026-12-07"), "lundi": day("2026-12-07"),
		"Montag": day("2026-12-07"), "lunes": day("2026-12-07"), "segunda-feira": day("2026-12-07"), "maandag": day("2026-12-07"),
		"friday": day("2026-12-11"), "last friday": day("2026-12-04"), "venerdì scorso": day("2026-12-04"),
		"saturday": day("2026-12-05"), "sabato": day("2026-12-05"), "lunedì 7 dicembre": day("2026-12-07"),
		// periods
		"this week": thisWeek, "questa settimana": thisWeek, "cette semaine": thisWeek, "diese Woche": thisWeek, "esta semana": thisWeek,
		"deze week": thisWeek, "week": thisWeek,
		"last week": lastWeek, "past week": lastWeek, "settimana scorsa": lastWeek, "la settimana scorsa": lastWeek,
		"la scorsa settimana": lastWeek, "semaine dernière": lastWeek, "la semaine dernière": lastWeek, "letzte Woche": lastWeek,
		"vergangene Woche": lastWeek, "semana pasada": lastWeek, "la semana pasada": lastWeek, "semana passada": lastWeek,
		"vorige week": lastWeek, "afgelopen week": lastWeek,
		"next week": nextWeek, "settimana prossima": nextWeek, "la semaine prochaine": nextWeek,
		"this month": thisMonth, "questo mese": thisMonth, "ce mois": thisMonth, "diesen Monat": thisMonth, "este mes": thisMonth,
		"deze maand": thisMonth,
		"last month": lastMonth, "mese scorso": lastMonth, "il mese scorso": lastMonth, "le mois dernier": lastMonth,
		"mois dernier": lastMonth, "letzten Monat": lastMonth, "letzter Monat": lastMonth, "el mes pasado": lastMonth,
		"mês passado": lastMonth, "o mês passado": lastMonth, "vorige maand": lastMonth, "afgelopen maand": lastMonth,
		"next month": nextMonth, "il mese prossimo": nextMonth, "el mes que viene": nextMonth,
		"this year": thisYear, "quest'anno": thisYear, "quest’anno": thisYear, "questo anno": thisYear, "cette année": thisYear,
		"dieses Jahr": thisYear, "este año": thisYear, "este ano": thisYear, "dit jaar": thisYear,
		"last year": lastYear, "anno scorso": lastYear, "l'anno scorso": lastYear, "l'année dernière": lastYear,
		"letztes Jahr": lastYear, "el año pasado": lastYear, "ano passado": lastYear, "o ano passado": lastYear, "vorig jaar": lastYear,
		// a while ago
		"3 days ago": day("2026-12-08"), "a week ago": day("2026-12-04"), "2 weeks ago": day("2026-11-27"), "a month ago": day("2026-11-11"),
		"a year ago": day("2025-12-11"), "3 giorni fa": day("2026-12-08"), "due settimane fa": day("2026-11-27"), "un mese fa": day("2026-11-11"),
		"un anno fa": day("2025-12-11"), "il y a 3 jours": day("2026-12-08"), "il y a une semaine": day("2026-12-04"),
		"vor 3 Tagen": day("2026-12-08"), "vor einer Woche": day("2026-12-04"), "vor einem Monat": day("2026-11-11"),
		"hace 3 días": day("2026-12-08"), "hace un mes": day("2026-11-11"), "há 3 dias": day("2026-12-08"), "3 dias atrás": day("2026-12-08"),
		"3 dagen geleden": day("2026-12-08"), "een maand geleden": day("2026-11-11"),
	}
	for typed, want := range cases {
		date, found := ReadFilterDate(typed, now)
		got := [2]string{date.First.String(), date.AfterLast.String()}
		if !found || got != want {
			t.Errorf("%q: got %v (found %v), want %v", typed, got, found, want)
		}
	}
	for _, typed := range []string{"", "anna", "dec 32", "31 feb", "1 d", "from", "invoice 2", "13/13", "w", "ma", "last", "december 1 anna"} {
		if date, found := ReadFilterDate(typed, now); found {
			t.Errorf("%q should not read as a date, got %v", typed, date)
		}
	}
}
