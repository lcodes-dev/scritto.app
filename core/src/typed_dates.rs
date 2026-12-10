//! Days and times typed in plain words, in English, Italian, French, German,
//! Spanish, Portuguese and Dutch: "tomorrow 10", "domani alle 15",
//! "in 3 days", "tra una settimana", "next month", "le 12 décembre",
//! "nächsten Freitag um 9 Uhr".

use jiff::civil::{Date, Time};
use jiff::{ToSpan, ZonedDateTime};

#[derive(Debug, Clone, PartialEq)]
pub struct TypedWhen {
    /// The typed words without the day and time: "call Anna".
    pub words_left: String,
    pub day: Option<Date>,
    pub time: Option<Time>,
}

/// Takes the day and the time out of the typed words.
pub fn read_typed_when(typed: &str, now: &ZonedDateTime) -> TypedWhen {
    let words = TypedWords::split(typed);
    let found_day = find_day(&words, now);
    let (day, time) = match &found_day {
        Some(found) => (Some(found.day), found.time),
        None => (None, None),
    };
    let found_time = match time {
        Some(_) => None,
        None => find_time(&words, found_day.as_ref()),
    };
    let mut taken_out: Vec<usize> = Vec::new();
    if let Some(found) = &found_day {
        taken_out.extend(found.words.clone());
    }
    if let Some(found) = &found_time {
        taken_out.extend(found.words.clone());
    }
    TypedWhen {
        words_left: words.without(&taken_out),
        day,
        time: time.or(found_time.map(|found| found.time)),
    }
}

/// Takes only the day out of the typed words, leaving any time in them.
pub fn take_typed_day(typed: &str, now: &ZonedDateTime) -> (String, Option<Date>) {
    let words = TypedWords::split(typed);
    match find_day(&words, now) {
        Some(found) => (words.without(&found.words.collect::<Vec<_>>()), Some(found.day)),
        None => (typed.to_owned(), None),
    }
}

/// The typed words as written, and lowercased without accents or end punctuation for comparing.
struct TypedWords<'typed> {
    written: Vec<&'typed str>,
    lowercase: Vec<String>,
    plain: Vec<String>,
}

impl<'typed> TypedWords<'typed> {
    fn split(typed: &'typed str) -> Self {
        let written: Vec<&str> = typed.split_whitespace().collect();
        let lowercase: Vec<String> = written
            .iter()
            .map(|word| word.trim_end_matches([',', '.', ';', '!', '?']).to_lowercase())
            .collect();
        let plain = lowercase.iter().map(|word| without_accents(word)).collect();
        TypedWords {
            written,
            lowercase,
            plain,
        }
    }

    fn len(&self) -> usize {
        self.written.len()
    }

    /// How many words from `position` on spell one of the phrases; the longest wins.
    fn phrase_at(&self, position: usize, phrases: &[&str]) -> Option<usize> {
        phrase_length_at(&self.plain, position, phrases)
    }

    fn written_phrase_at(&self, position: usize, phrases: &[&str]) -> Option<usize> {
        phrase_length_at(&self.lowercase, position, phrases)
    }

    fn without(&self, positions: &[usize]) -> String {
        self.written
            .iter()
            .enumerate()
            .filter(|(position, _)| !positions.contains(position))
            .map(|(_, word)| *word)
            .collect::<Vec<_>>()
            .join(" ")
    }
}

fn phrase_length_at(words: &[String], position: usize, phrases: &[&str]) -> Option<usize> {
    phrases
        .iter()
        .map(|phrase| phrase.split(' ').collect::<Vec<_>>())
        .filter(|phrase_words| {
            phrase_words.len() <= words.len().saturating_sub(position)
                && phrase_words
                    .iter()
                    .enumerate()
                    .all(|(offset, word)| words[position + offset] == *word)
        })
        .map(|phrase_words| phrase_words.len())
        .max()
}

fn without_accents(word: &str) -> String {
    word.chars()
        .map(|character| match character {
            'à' | 'á' | 'â' | 'ã' | 'ä' => 'a',
            'è' | 'é' | 'ê' | 'ë' => 'e',
            'ì' | 'í' | 'î' | 'ï' => 'i',
            'ò' | 'ó' | 'ô' | 'õ' | 'ö' => 'o',
            'ù' | 'ú' | 'û' | 'ü' => 'u',
            'ç' => 'c',
            'ñ' => 'n',
            '’' => '\'',
            other => other,
        })
        .collect()
}

const TODAY: &[&str] = &[
    "today",
    "oggi",
    "aujourd'hui",
    "aujourdhui",
    "heute",
    "hoy",
    "hoje",
    "vandaag",
];
const TOMORROW: &[&str] = &["tomorrow", "domani", "demain", "morgen", "manana", "amanha"];
const DAY_AFTER_TOMORROW: &[&str] = &[
    "day after tomorrow",
    "the day after tomorrow",
    "dopodomani",
    "apres-demain",
    "apres demain",
    "ubermorgen",
    "pasado manana",
    "depois de amanha",
    "overmorgen",
];
const WEEKEND: &[&str] = &[
    "weekend",
    "this weekend",
    "fine settimana",
    "questo fine settimana",
    "week-end",
    "ce week-end",
    "wochenende",
    "fin de semana",
    "este fin de semana",
    "fim de semana",
    "este fim de semana",
    "dit weekend",
];

/// Monday first. English names may be shortened ("fri", "thurs"); the others are written in full.
const ENGLISH_WEEKDAYS: [&str; 7] = [
    "monday",
    "tuesday",
    "wednesday",
    "thursday",
    "friday",
    "saturday",
    "sunday",
];
const WEEKDAYS: [&[&str]; 7] = [
    &["lunedi", "lundi", "montag", "lunes", "segunda-feira", "maandag"],
    &["martedi", "mardi", "dienstag", "martes", "terca-feira", "dinsdag"],
    &[
        "mercoledi",
        "mercredi",
        "mittwoch",
        "miercoles",
        "quarta-feira",
        "woensdag",
    ],
    &["giovedi", "jeudi", "donnerstag", "jueves", "quinta-feira", "donderdag"],
    &["venerdi", "vendredi", "freitag", "viernes", "sexta-feira", "vrijdag"],
    &["sabato", "samedi", "samstag", "sabado", "zaterdag"],
    &["domenica", "dimanche", "sonntag", "domingo", "zondag"],
];

const MONTHS: [&[&str]; 12] = [
    &[
        "january", "jan", "gennaio", "gen", "janvier", "januar", "janner", "enero", "janeiro", "januari",
    ],
    &[
        "february",
        "feb",
        "febbraio",
        "fevrier",
        "februar",
        "febrero",
        "fevereiro",
        "februari",
    ],
    &["march", "mar", "marzo", "mars", "marz", "marco", "maart"],
    &["april", "apr", "aprile", "avril", "abril"],
    &["may", "maggio", "mai", "mayo", "maio", "mei"],
    &["june", "jun", "giugno", "juin", "juni", "junio", "junho"],
    &["july", "jul", "luglio", "juillet", "juli", "julio", "julho"],
    &["august", "aug", "agosto", "aout", "augustus"],
    &[
        "september",
        "sep",
        "sept",
        "settembre",
        "septembre",
        "septiembre",
        "setembro",
    ],
    &["october", "oct", "ottobre", "octobre", "oktober", "octubre", "outubro"],
    &["november", "nov", "novembre", "noviembre", "novembro"],
    &[
        "december",
        "dec",
        "dicembre",
        "decembre",
        "dezember",
        "diciembre",
        "dezembro",
    ],
];

/// "in 3 days", "tra 3 giorni", "dans 3 jours", "in 3 Tagen", "en 3 días", "daqui a 3 dias", "over 3 dagen".
const IN: &[&str] = &["in", "tra", "fra", "dans", "en", "dentro de", "em", "daqui a", "over"];
const NUMBER_WORDS: [&[&str]; 10] = [
    &[
        "a", "an", "one", "un", "una", "uno", "une", "ein", "eine", "einer", "einem", "einen", "um", "uma", "een",
    ],
    &["two", "due", "deux", "zwei", "dos", "dois", "duas", "twee"],
    &["three", "tre", "trois", "drei", "tres", "drie"],
    &["four", "quattro", "quatre", "vier", "cuatro", "quatro"],
    &["five", "cinque", "cinq", "funf", "cinco", "vijf"],
    &["six", "sei", "sechs", "seis", "zes"],
    &["seven", "sette", "sept", "sieben", "siete", "sete", "zeven"],
    &["eight", "otto", "huit", "acht", "ocho", "oito"],
    &["nine", "nove", "neuf", "neun", "nueve", "negen"],
    &["ten", "dieci", "dix", "zehn", "diez", "dez", "tien"],
];

#[derive(Clone, Copy, PartialEq)]
enum Unit {
    Minutes,
    Hours,
    Days,
    Weeks,
    Months,
}

const UNITS: [(Unit, &[&str]); 5] = [
    (
        Unit::Minutes,
        &[
            "min", "mins", "minute", "minutes", "minuto", "minuti", "minuten", "minutos",
        ],
    ),
    (
        Unit::Hours,
        &[
            "h", "hour", "hours", "ora", "ore", "heure", "heures", "stunde", "stunden", "hora", "horas", "uur", "uren",
        ],
    ),
    (
        Unit::Days,
        &[
            "d", "day", "days", "giorno", "giorni", "jour", "jours", "tag", "tage", "tagen", "dia", "dias", "dag",
            "dagen",
        ],
    ),
    (
        Unit::Weeks,
        &[
            "w",
            "week",
            "weeks",
            "settimana",
            "settimane",
            "semaine",
            "semaines",
            "woche",
            "wochen",
            "semana",
            "semanas",
            "weken",
        ],
    ),
    (
        Unit::Months,
        &[
            "month", "months", "mese", "mesi", "mois", "monat", "monate", "monaten", "mes", "meses", "maand", "maanden",
        ],
    ),
];

/// "next week", "la prossima settimana", "nächsten Monat", "volgende vrijdag".
const NEXT_BEFORE: &[&str] = &[
    "next",
    "prossimo",
    "prossima",
    "prochain",
    "prochaine",
    "nachste",
    "nachsten",
    "nachster",
    "kommende",
    "kommenden",
    "proximo",
    "proxima",
    "volgende",
    "volgend",
    "komende",
];
/// "settimana prossima", "la semaine prochaine", "el mes que viene", "a semana que vem".
const NEXT_AFTER: &[&str] = &[
    "prossimo",
    "prossima",
    "prochain",
    "prochaine",
    "que viene",
    "que vem",
    "proximo",
    "proxima",
];

/// Words in front of a day that go with it: "on Friday", "il 12 dicembre", "am Montag", "entro venerdì".
const BEFORE_A_DAY: &[&str] = &[
    "on", "the", "by", "il", "lo", "la", "le", "el", "nel", "nella", "entro", "per", "am", "op", "na",
];

struct FoundDay {
    words: std::ops::Range<usize>,
    day: Date,
    /// Set when the words name a moment, like "in 2 hours".
    time: Option<Time>,
}

fn find_day(words: &TypedWords, now: &ZonedDateTime) -> Option<FoundDay> {
    (0..words.len()).find_map(|position| {
        let (length, day, time) = day_at(words, position, now)?;
        let first = match position.checked_sub(1) {
            Some(before) if words.phrase_at(before, BEFORE_A_DAY).is_some() => before,
            _ => position,
        };
        Some(FoundDay {
            words: first..position + length,
            day,
            time,
        })
    })
}

/// How many words from `position` name a day, the day, and a time when they name a moment.
fn day_at(words: &TypedWords, position: usize, now: &ZonedDateTime) -> Option<(usize, Date, Option<Time>)> {
    let today = now.date();
    if let Some(found) = amount_from_now_at(words, position, now) {
        return Some(found);
    }
    if let Some((length, day)) = next_period_at(words, position, today) {
        return Some((length, day, None));
    }
    if let Some(length) = words.phrase_at(position, DAY_AFTER_TOMORROW) {
        return Some((length, today.checked_add(2.days()).ok()?, None));
    }
    if let Some(length) = words.phrase_at(position, TODAY) {
        return Some((length, today, None));
    }
    if let Some(length) = words.phrase_at(position, TOMORROW) {
        return Some((length, today.tomorrow().ok()?, None));
    }
    if let Some(length) = words.phrase_at(position, WEEKEND) {
        return Some((length, next_weekday(today, 5)?, None));
    }
    if let Some(weekday) = weekday_named(&words.plain[position]) {
        return Some((1, next_weekday(today, weekday)?, None));
    }
    day_and_month_at(words, position, today).map(|(length, day)| (length, day, None))
}

fn amount_from_now_at(words: &TypedWords, position: usize, now: &ZonedDateTime) -> Option<(usize, Date, Option<Time>)> {
    let in_length = words.phrase_at(position, IN)?;
    let amount_position = position + in_length;
    let amount_word = words.plain.get(amount_position)?;
    let (amount, unit, length) = match (amount_written_as(amount_word), words.plain.get(amount_position + 1)) {
        (Some(amount), Some(unit_word)) if unit_named(unit_word).is_some() => {
            (amount, unit_named(unit_word)?, in_length + 2)
        }
        _ => {
            let digits = amount_word.trim_end_matches(|character: char| character.is_alphabetic());
            let unit = unit_named(&amount_word[digits.len()..])?;
            (digits.parse().ok()?, unit, in_length + 1)
        }
    };
    let today = now.date();
    match unit {
        Unit::Minutes | Unit::Hours => {
            let span = if unit == Unit::Hours {
                amount.hours()
            } else {
                amount.minutes()
            };
            let moment = now.checked_add(span).ok()?;
            let time = Time::new(moment.hour(), moment.minute(), 0, 0).ok()?;
            Some((length, moment.date(), Some(time)))
        }
        Unit::Days => Some((length, today.checked_add(amount.days()).ok()?, None)),
        Unit::Weeks => Some((length, today.checked_add(amount.weeks()).ok()?, None)),
        Unit::Months => Some((length, today.checked_add(amount.months()).ok()?, None)),
    }
}

fn amount_written_as(word: &str) -> Option<i64> {
    if let Ok(amount) = word.parse::<i64>() {
        return (1..=999).contains(&amount).then_some(amount);
    }
    NUMBER_WORDS
        .iter()
        .position(|spellings| spellings.contains(&word))
        .map(|index| index as i64 + 1)
}

fn unit_named(word: &str) -> Option<Unit> {
    UNITS
        .iter()
        .find(|(_, names)| names.contains(&word))
        .map(|(unit, _)| *unit)
}

/// "next week" is next Monday, "next month" the first of next month, "next Friday" the coming Friday.
fn next_period_at(words: &TypedWords, position: usize, today: Date) -> Option<(usize, Date)> {
    let (period_position, length_without_period) = match words.phrase_at(position, NEXT_BEFORE) {
        Some(length) => (position + length, length),
        None => (position, 0),
    };
    let period_word = words.plain.get(period_position)?;
    let day = if let Some(weekday) = weekday_named(period_word) {
        next_weekday(today, weekday)?
    } else {
        match unit_named(period_word)? {
            Unit::Weeks => next_weekday(today, 0)?,
            Unit::Months => today.first_of_month().checked_add(1.month()).ok()?,
            _ => return None,
        }
    };
    if length_without_period > 0 {
        return Some((length_without_period + 1, day));
    }
    let next_after_length = words.phrase_at(period_position + 1, NEXT_AFTER)?;
    Some((1 + next_after_length, day))
}

/// 0 for Monday.
fn weekday_named(word: &str) -> Option<i8> {
    let english = ENGLISH_WEEKDAYS
        .iter()
        .position(|name| word.len() >= 3 && name.starts_with(word));
    english
        .or_else(|| WEEKDAYS.iter().position(|names| names.contains(&word)))
        .map(|index| index as i8)
}

/// The first such weekday after today.
fn next_weekday(today: Date, weekday: i8) -> Option<Date> {
    let days_ahead = (weekday as i64 - today.weekday().to_monday_zero_offset() as i64 + 6).rem_euclid(7) + 1;
    today.checked_add(days_ahead.days()).ok()
}

/// "12 dec", "12 dicembre", "12. Dezember", "12 de diciembre", "dec 12", "1st of may", "1er mai".
/// A day already past this year is next year's.
fn day_and_month_at(words: &TypedWords, position: usize, today: Date) -> Option<(usize, Date)> {
    let (day_of_month, month, length) = if let Some(day_of_month) = day_of_month_written_as(&words.plain[position]) {
        let between = words.phrase_at(position + 1, &["de", "of"]).unwrap_or(0);
        let month = month_named(words.plain.get(position + 1 + between)?)?;
        (day_of_month, month, 2 + between)
    } else {
        let month = month_named(&words.plain[position])?;
        (day_of_month_written_as(words.plain.get(position + 1)?)?, month, 2)
    };
    let this_year = Date::new(today.year(), month, day_of_month).ok()?;
    if this_year >= today {
        Some((length, this_year))
    } else {
        Some((length, Date::new(today.year() + 1, month, day_of_month).ok()?))
    }
}

fn day_of_month_written_as(word: &str) -> Option<i8> {
    let digits = ["st", "nd", "rd", "th", "er"]
        .iter()
        .find_map(|ending| word.strip_suffix(ending))
        .unwrap_or(word);
    digits.parse::<i8>().ok().filter(|day| (1..=31).contains(day))
}

fn month_named(word: &str) -> Option<i8> {
    MONTHS
        .iter()
        .position(|names| names.contains(&word))
        .map(|index| index as i8 + 1)
}

/// "at 15", "alle 15", "à 10h", "um 9 Uhr", "a las 10", "às 10", "om 10 uur".
const AT: &[&str] = &[
    "at", "@", "alle", "alle ore", "ore", "verso le", "à", "um", "a las", "a la", "às", "om",
];
const HOUR_WORDS_AFTER: &[&str] = &["uhr", "uur", "h", "o'clock", "heures", "heure"];
const AFTERNOON_AFTER: &[&str] = &[
    "pm",
    "p.m",
    "di pomeriggio",
    "del pomeriggio",
    "di sera",
    "della sera",
    "de l'apres-midi",
    "du soir",
    "de la tarde",
    "de la noche",
    "da tarde",
    "da noite",
    "nachmittags",
    "abends",
    "'s middags",
    "'s avonds",
];
const MORNING_AFTER: &[&str] = &[
    "am",
    "a.m",
    "di mattina",
    "del mattino",
    "della mattina",
    "du matin",
    "de la manana",
    "da manha",
    "morgens",
    "'s ochtends",
];
const NOON: &[&str] = &[
    "noon",
    "a mezzogiorno",
    "midday",
    "mezzogiorno",
    "midi",
    "mittag",
    "mediodia",
    "meio-dia",
];
const MIDNIGHT: &[&str] = &[
    "midnight",
    "a mezzanotte",
    "mezzanotte",
    "minuit",
    "mitternacht",
    "medianoche",
    "meia-noite",
    "middernacht",
];

struct FoundTime {
    words: std::ops::Range<usize>,
    time: Time,
}

/// A time written with a colon, "h", "am" or "pm" counts anywhere; a bare hour
/// only after a word like "at" or right after the day ("tomorrow 10").
fn find_time(words: &TypedWords, found_day: Option<&FoundDay>) -> Option<FoundTime> {
    let is_in_the_day = |position: usize| found_day.is_some_and(|found| found.words.contains(&position));
    (0..words.len())
        .filter(|position| !is_in_the_day(*position))
        .find_map(|position| {
            let at_length = words.written_phrase_at(position, AT).unwrap_or(0);
            let time_position = position + at_length;
            if is_in_the_day(time_position) {
                return None;
            }
            if let Some(length) = words.phrase_at(time_position, NOON) {
                return Some(FoundTime {
                    words: position..time_position + length,
                    time: Time::new(12, 0, 0, 0).ok()?,
                });
            }
            if let Some(length) = words.phrase_at(time_position, MIDNIGHT) {
                return Some(FoundTime {
                    words: position..time_position + length,
                    time: Time::midnight(),
                });
            }
            let time_word = words.plain.get(time_position)?;
            let follows_the_day = found_day.is_some_and(|found| found.words.end == time_position);
            let (hour, minute, written_as_a_time) = hour_and_minute_written_as(time_word)?;
            let after = time_position + 1;
            let hour_word_length = words.phrase_at(after, HOUR_WORDS_AFTER).unwrap_or(0);
            let afternoon_length = words.phrase_at(after + hour_word_length, AFTERNOON_AFTER);
            let morning_length = words.phrase_at(after + hour_word_length, MORNING_AFTER);
            let part_of_day_length = afternoon_length.or(morning_length).unwrap_or(0);
            let is_a_time =
                written_as_a_time || at_length > 0 || follows_the_day || hour_word_length > 0 || part_of_day_length > 0;
            if !is_a_time {
                return None;
            }
            let is_afternoon = afternoon_length.is_some() || time_word.ends_with("pm");
            let is_morning = morning_length.is_some() || time_word.ends_with("am");
            let hour = match hour {
                12 if is_morning => 0,
                hour if is_afternoon && hour < 12 => hour + 12,
                hour => hour,
            };
            Some(FoundTime {
                words: position..after + hour_word_length + part_of_day_length,
                time: Time::new(hour, minute, 0, 0).ok()?,
            })
        })
}

/// "10", "10:30", "10.30", "3pm", "11:15am", "10h", "10h30"; and whether it could only be a time.
fn hour_and_minute_written_as(word: &str) -> Option<(i8, i8, bool)> {
    let without_part_of_day = word.strip_suffix("pm").or_else(|| word.strip_suffix("am"));
    let digits = without_part_of_day.unwrap_or(word);
    let separated = digits
        .split_once(':')
        .or_else(|| digits.split_once('h'))
        .or_else(|| digits.split_once('.'));
    let (hour, minute) = match separated {
        Some((hour, "")) => (hour.parse::<i8>().ok()?, 0),
        Some((hour, minute)) if minute.len() == 2 => (hour.parse::<i8>().ok()?, minute.parse::<i8>().ok()?),
        Some(_) => return None,
        None => (digits.parse::<i8>().ok()?, 0),
    };
    let written_as_a_time = without_part_of_day.is_some() || digits.contains(':') || digits.contains('h');
    ((0..=23).contains(&hour) && (0..=59).contains(&minute)).then_some((hour, minute, written_as_a_time))
}

#[cfg(test)]
mod tests {
    use super::*;

    // Thursday 3 December 2026, 10:15 in Rome.
    fn now() -> ZonedDateTime {
        "2026-12-03T10:15:00[Europe/Rome]".parse().unwrap()
    }

    fn read(typed: &str) -> (String, Option<String>, Option<String>) {
        let when = read_typed_when(typed, &now());
        (
            when.words_left,
            when.day.map(|day| day.to_string()),
            when.time.map(|time| time.strftime("%H:%M").to_string()),
        )
    }

    fn day_of(typed: &str) -> Option<String> {
        read(typed).1
    }

    fn time_of(typed: &str) -> Option<String> {
        read(typed).2
    }

    #[test]
    fn days_and_times_are_taken_out_of_the_words() {
        assert_eq!(
            read("call Anna tomorrow 10"),
            ("call Anna".into(), Some("2026-12-04".into()), Some("10:00".into()))
        );
        assert_eq!(
            read("chiamare Anna domani alle 15"),
            ("chiamare Anna".into(), Some("2026-12-04".into()), Some("15:00".into()))
        );
        assert_eq!(
            read("appeler Anne demain à 10h30"),
            ("appeler Anne".into(), Some("2026-12-04".into()), Some("10:30".into()))
        );
        assert_eq!(
            read("Anna anrufen am Freitag um 9 Uhr"),
            ("Anna anrufen".into(), Some("2026-12-04".into()), Some("09:00".into()))
        );
        assert_eq!(
            read("llamar a Ana mañana a las 18"),
            ("llamar a Ana".into(), Some("2026-12-04".into()), Some("18:00".into()))
        );
        assert_eq!(
            read("ligar para Ana amanhã às 9"),
            ("ligar para Ana".into(), Some("2026-12-04".into()), Some("09:00".into()))
        );
        assert_eq!(
            read("Anna bellen morgen om 14 uur"),
            ("Anna bellen".into(), Some("2026-12-04".into()), Some("14:00".into()))
        );
        assert_eq!(read("buy 2 lemons"), ("buy 2 lemons".into(), None, None));
        assert_eq!(read("buy a 10 pack"), ("buy a 10 pack".into(), None, None));
    }

    #[test]
    fn days_named_in_each_language_are_understood() {
        assert_eq!(day_of("today"), Some("2026-12-03".into()));
        assert_eq!(day_of("oggi"), Some("2026-12-03".into()));
        assert_eq!(day_of("aujourd'hui"), Some("2026-12-03".into()));
        assert_eq!(day_of("dopodomani"), Some("2026-12-05".into()));
        assert_eq!(day_of("the day after tomorrow"), Some("2026-12-05".into()));
        assert_eq!(day_of("pasado mañana"), Some("2026-12-05".into()));
        assert_eq!(day_of("übermorgen"), Some("2026-12-05".into()));
        assert_eq!(day_of("fri"), Some("2026-12-04".into()));
        assert_eq!(day_of("lunedì"), Some("2026-12-07".into()));
        assert_eq!(day_of("lunedi"), Some("2026-12-07".into()));
        assert_eq!(day_of("mercredi"), Some("2026-12-09".into()));
        assert_eq!(day_of("Donnerstag"), Some("2026-12-10".into()));
        assert_eq!(day_of("sábado"), Some("2026-12-05".into()));
        assert_eq!(day_of("segunda-feira"), Some("2026-12-07".into()));
        assert_eq!(day_of("zondag"), Some("2026-12-06".into()));
        assert_eq!(day_of("weekend"), Some("2026-12-05".into()));
        assert_eq!(day_of("nel fine settimana"), Some("2026-12-05".into()));
    }

    #[test]
    fn amounts_count_from_today() {
        assert_eq!(day_of("in 3 days"), Some("2026-12-06".into()));
        assert_eq!(day_of("in a week"), Some("2026-12-10".into()));
        assert_eq!(day_of("in two weeks"), Some("2026-12-17".into()));
        assert_eq!(day_of("in a month"), Some("2027-01-03".into()));
        assert_eq!(day_of("tra 3 giorni"), Some("2026-12-06".into()));
        assert_eq!(day_of("fra una settimana"), Some("2026-12-10".into()));
        assert_eq!(day_of("dans deux jours"), Some("2026-12-05".into()));
        assert_eq!(day_of("in einer Woche"), Some("2026-12-10".into()));
        assert_eq!(day_of("dentro de 3 días"), Some("2026-12-06".into()));
        assert_eq!(day_of("daqui a 2 semanas"), Some("2026-12-17".into()));
        assert_eq!(day_of("over 3 dagen"), Some("2026-12-06".into()));
        assert_eq!(day_of("in 5d"), Some("2026-12-08".into()));
    }

    #[test]
    fn hours_from_now_give_a_day_and_a_time() {
        assert_eq!(
            read("call back in 2 hours"),
            ("call back".into(), Some("2026-12-03".into()), Some("12:15".into()))
        );
        assert_eq!(
            read("tra 30 minuti"),
            ("".into(), Some("2026-12-03".into()), Some("10:45".into()))
        );
        assert_eq!(
            read("in 3h"),
            ("".into(), Some("2026-12-03".into()), Some("13:15".into()))
        );
    }

    #[test]
    fn next_week_is_monday_and_next_month_its_first_day() {
        assert_eq!(day_of("next week"), Some("2026-12-07".into()));
        assert_eq!(day_of("la prossima settimana"), Some("2026-12-07".into()));
        assert_eq!(day_of("settimana prossima"), Some("2026-12-07".into()));
        assert_eq!(day_of("la semaine prochaine"), Some("2026-12-07".into()));
        assert_eq!(day_of("nächste Woche"), Some("2026-12-07".into()));
        assert_eq!(day_of("la semana que viene"), Some("2026-12-07".into()));
        assert_eq!(day_of("volgende week"), Some("2026-12-07".into()));
        assert_eq!(day_of("next month"), Some("2027-01-01".into()));
        assert_eq!(day_of("il mese prossimo"), Some("2027-01-01".into()));
        assert_eq!(day_of("le mois prochain"), Some("2027-01-01".into()));
        assert_eq!(day_of("nächsten Monat"), Some("2027-01-01".into()));
        assert_eq!(day_of("el próximo mes"), Some("2027-01-01".into()));
        assert_eq!(day_of("next friday"), Some("2026-12-04".into()));
        assert_eq!(day_of("venerdì prossimo"), Some("2026-12-04".into()));
        assert_eq!(
            read("pay rent next month"),
            ("pay rent".into(), Some("2027-01-01".into()), None)
        );
    }

    #[test]
    fn dates_with_a_month_name_are_understood() {
        assert_eq!(day_of("12 dec"), Some("2026-12-12".into()));
        assert_eq!(day_of("il 24 dicembre"), Some("2026-12-24".into()));
        assert_eq!(day_of("le 1er janvier"), Some("2027-01-01".into()));
        assert_eq!(day_of("am 12. Dezember"), Some("2026-12-12".into()));
        assert_eq!(day_of("el 5 de enero"), Some("2027-01-05".into()));
        assert_eq!(day_of("march 3rd"), Some("2027-03-03".into()));
        assert_eq!(day_of("1 dec"), Some("2027-12-01".into()));
    }

    #[test]
    fn times_are_written_in_many_ways() {
        assert_eq!(time_of("lunch 12:30 friday"), Some("12:30".into()));
        assert_eq!(time_of("gym 7pm"), Some("19:00".into()));
        assert_eq!(time_of("gym 7 pm"), Some("19:00".into()));
        assert_eq!(time_of("alle 10.30"), Some("10:30".into()));
        assert_eq!(time_of("alle 3 di pomeriggio"), Some("15:00".into()));
        assert_eq!(time_of("rdv 15h"), Some("15:00".into()));
        assert_eq!(time_of("Treffen 10 Uhr"), Some("10:00".into()));
        assert_eq!(time_of("pranzo a mezzogiorno"), Some("12:00".into()));
        assert_eq!(time_of("12am"), Some("00:00".into()));
        assert_eq!(time_of("version 1.5"), None);
    }

    #[test]
    fn only_the_day_can_be_taken_out() {
        assert_eq!(
            take_typed_day("call Anna tomorrow 10", &now()),
            ("call Anna 10".into(), "2026-12-04".parse().ok())
        );
        assert_eq!(
            take_typed_day("read the manual", &now()),
            ("read the manual".into(), None)
        );
    }
}
