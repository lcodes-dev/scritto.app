//! When a conversation comes back from Later: the preset choices, and times
//! typed in plain words ("fri 9am", "in 2 days", "tomorrow 14:30", "12 dec").

use jiff::civil::{Date, Time};
use jiff::{ToSpan, ZonedDateTime};
use serde::Serialize;
use ts_rs::TS;

use crate::time_labels::later_label;

#[derive(Debug, Clone, PartialEq, Serialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct LaterChoice {
    /// "Tomorrow", or the typed words.
    pub name: String,
    /// "Fri 4 Dec, 09:00".
    pub time_label: String,
    #[ts(type = "number")]
    pub until: i64,
}

const MORNING: (i8, i8) = (9, 0);
const EVENING: (i8, i8) = (18, 0);
const WEEKDAYS: [&str; 7] = [
    "monday",
    "tuesday",
    "wednesday",
    "thursday",
    "friday",
    "saturday",
    "sunday",
];
const MONTHS: [&str; 12] = [
    "jan", "feb", "mar", "apr", "may", "jun", "jul", "aug", "sep", "oct", "nov", "dec",
];

pub fn later_presets(now: &ZonedDateTime) -> Vec<LaterChoice> {
    let today = now.date();
    let in_three_hours = now.checked_add(3.hours()).ok();
    let this_evening = at(today, EVENING, now).filter(|evening| evening.timestamp() > now.timestamp());
    let later_today = this_evening.or(in_three_hours);
    let tomorrow = today.tomorrow().ok().and_then(|day| at(day, MORNING, now));
    let saturday = next_weekday(today, 5).and_then(|day| at(day, MORNING, now));
    let monday = next_weekday(today, 0).and_then(|day| at(day, MORNING, now));
    [
        ("Later today", later_today),
        ("Tomorrow", tomorrow),
        ("This weekend", saturday),
        ("Next week", monday),
    ]
    .into_iter()
    .filter_map(|(name, moment)| Some(choice(name, &moment?, now)))
    .collect()
}

/// The moment typed words mean, if they make sense as a future time.
pub fn typed_later_time(typed: &str, now: &ZonedDateTime) -> Option<LaterChoice> {
    let typed = typed.trim().to_lowercase();
    let words: Vec<&str> = typed.split_whitespace().collect();
    let moment = match words.as_slice() {
        ["in", amount, unit] => in_amount(amount.parse().ok()?, unit, now),
        ["in", amount_and_unit] => {
            let digits = amount_and_unit.trim_end_matches(|c: char| c.is_alphabetic());
            in_amount(digits.parse().ok()?, &amount_and_unit[digits.len()..], now)
        }
        ["tonight"] => at(now.date(), (20, 0), now),
        ["next", "week"] => next_weekday(now.date(), 0).and_then(|day| at(day, MORNING, now)),
        ["weekend"] | ["this", "weekend"] => next_weekday(now.date(), 5).and_then(|day| at(day, MORNING, now)),
        _ => day_and_time(&words, now),
    }?;
    (moment.timestamp() > now.timestamp()).then(|| choice(&typed, &moment, now))
}

fn choice(name: &str, moment: &ZonedDateTime, now: &ZonedDateTime) -> LaterChoice {
    LaterChoice {
        name: name.to_owned(),
        time_label: later_label(moment, now),
        until: moment.timestamp().as_second(),
    }
}

fn in_amount(amount: i64, unit: &str, now: &ZonedDateTime) -> Option<ZonedDateTime> {
    let span = match unit {
        "m" | "min" | "mins" | "minute" | "minutes" => amount.minutes(),
        "h" | "hour" | "hours" => amount.hours(),
        "d" | "day" | "days" => amount.days(),
        "w" | "week" | "weeks" => amount.weeks(),
        _ => return None,
    };
    now.checked_add(span).ok()
}

/// A day ("tomorrow", "fri", "12 dec", "12/12", "2026-12-12"), a time ("9am", "14:30"), or both.
fn day_and_time(words: &[&str], now: &ZonedDateTime) -> Option<ZonedDateTime> {
    let (day, time) = match words {
        [only] => match time_of_day(only) {
            Some(time) => (None, Some(time)),
            None => (Some(day_named(&[only], now)?), None),
        },
        [first, second] => match time_of_day(second) {
            Some(time) => (Some(day_named(&[first], now)?), Some(time)),
            None => (Some(day_named(&[first, second], now)?), None),
        },
        [first, second, third] => (Some(day_named(&[first, second], now)?), Some(time_of_day(third)?)),
        _ => return None,
    };
    match (day, time) {
        (Some(day), time) => at(day, time.unwrap_or(MORNING), now),
        (None, Some(time)) => {
            let today = at(now.date(), time, now)?;
            if today.timestamp() > now.timestamp() {
                Some(today)
            } else {
                at(now.date().tomorrow().ok()?, time, now)
            }
        }
        (None, None) => None,
    }
}

fn day_named(words: &[&str], now: &ZonedDateTime) -> Option<Date> {
    let today = now.date();
    if let [word] = words {
        match *word {
            "today" => return Some(today),
            "tomorrow" | "tmr" => return today.tomorrow().ok(),
            _ => {}
        }
        if let Some(weekday) = WEEKDAYS
            .iter()
            .position(|name| word.len() >= 3 && name.starts_with(word))
        {
            return next_weekday(today, weekday as i8);
        }
        if let Ok(date) = word.parse::<Date>() {
            return Some(date);
        }
        if let Some((day, month)) = word.split_once('/') {
            return next_date(day.parse().ok()?, month.parse().ok()?, today);
        }
    }
    if let [first, second] = words {
        let month_of = |word: &str| {
            MONTHS
                .iter()
                .position(|month| word.starts_with(month))
                .map(|index| index as i8 + 1)
        };
        if let (Ok(day), Some(month)) = (first.parse(), month_of(second)) {
            return next_date(day, month, today);
        }
        if let (Some(month), Ok(day)) = (month_of(first), second.parse()) {
            return next_date(day, month, today);
        }
    }
    None
}

/// "9am", "9:30", "14:30", "9.30pm" or "noon".
fn time_of_day(word: &str) -> Option<(i8, i8)> {
    if word == "noon" {
        return Some((12, 0));
    }
    let (digits, add_twelve) = match (word.strip_suffix("am"), word.strip_suffix("pm")) {
        (Some(digits), _) => (digits, false),
        (_, Some(digits)) => (digits, true),
        _ if word.contains([':', '.']) => (word, false),
        _ => return None,
    };
    let (hour, minute) = match digits.split_once([':', '.']) {
        Some((hour, minute)) => (hour.parse::<i8>().ok()?, minute.parse::<i8>().ok()?),
        None => (digits.parse::<i8>().ok()?, 0),
    };
    let hour = if add_twelve && hour < 12 { hour + 12 } else { hour };
    ((0..24).contains(&hour) && (0..60).contains(&minute)).then_some((hour, minute))
}

/// The next day with this weekday (0 is Monday), never today.
fn next_weekday(today: Date, weekday: i8) -> Option<Date> {
    let days_ahead = (weekday - today.weekday().to_monday_zero_offset()).rem_euclid(7);
    let days_ahead = if days_ahead == 0 { 7 } else { days_ahead };
    today.checked_add(i64::from(days_ahead).days()).ok()
}

/// This year's date, or next year's once it has passed.
fn next_date(day: i8, month: i8, today: Date) -> Option<Date> {
    let this_year = Date::new(today.year(), month, day).ok()?;
    if this_year >= today {
        Some(this_year)
    } else {
        Date::new(today.year() + 1, month, day).ok()
    }
}

fn at(day: Date, (hour, minute): (i8, i8), now: &ZonedDateTime) -> Option<ZonedDateTime> {
    let time = Time::new(hour, minute, 0, 0).ok()?;
    day.to_datetime(time).to_zoned_datetime(now.time_zone().clone()).ok()
}

#[cfg(test)]
mod tests {
    use super::*;

    // Thursday 3 December 2026, 10:15 in Rome.
    fn now() -> ZonedDateTime {
        "2026-12-03T10:15:00[Europe/Rome]".parse().unwrap()
    }

    fn typed(words: &str) -> Option<String> {
        typed_later_time(words, &now()).map(|choice| choice.time_label)
    }

    #[test]
    fn presets_are_this_evening_tomorrow_morning_saturday_and_monday() {
        let labels: Vec<String> = later_presets(&now())
            .into_iter()
            .map(|choice| format!("{}: {}", choice.name, choice.time_label))
            .collect();
        assert_eq!(
            labels,
            [
                "Later today: Today, 18:00",
                "Tomorrow: Tomorrow, 09:00",
                "This weekend: Sat 5 Dec, 09:00",
                "Next week: Mon 7 Dec, 09:00"
            ]
        );
    }

    #[test]
    fn typed_days_and_times_are_understood() {
        assert_eq!(typed("sat 9am").as_deref(), Some("Sat 5 Dec, 09:00"));
        assert_eq!(typed("saturday").as_deref(), Some("Sat 5 Dec, 09:00"));
        assert_eq!(typed("fri 2pm").as_deref(), Some("Tomorrow, 14:00"));
        assert_eq!(typed("thu").as_deref(), Some("Thu 10 Dec, 09:00"));
        assert_eq!(typed("tomorrow 14:30").as_deref(), Some("Tomorrow, 14:30"));
        assert_eq!(typed("3pm").as_deref(), Some("Today, 15:00"));
        assert_eq!(typed("8am").as_deref(), Some("Tomorrow, 08:00"));
        assert_eq!(typed("tonight").as_deref(), Some("Today, 20:00"));
        assert_eq!(typed("12 dec").as_deref(), Some("Sat 12 Dec, 09:00"));
        assert_eq!(typed("jan 5 noon").as_deref(), Some("Tue 5 Jan 2027, 12:00"));
        assert_eq!(typed("1/3").as_deref(), Some("Mon 1 Mar 2027, 09:00"));
        assert_eq!(typed("2026-12-24 16:00").as_deref(), Some("Thu 24 Dec, 16:00"));
    }

    #[test]
    fn typed_amounts_count_from_now() {
        assert_eq!(typed("in 2 days").as_deref(), Some("Sat 5 Dec, 10:15"));
        assert_eq!(typed("in 3h").as_deref(), Some("Today, 13:15"));
        assert_eq!(typed("in 1 week").as_deref(), Some("Thu 10 Dec, 10:15"));
    }

    #[test]
    fn words_that_are_not_a_future_time_give_nothing() {
        assert_eq!(typed("someday"), None);
        assert_eq!(typed("25:00"), None);
        assert_eq!(typed("in 2 fortnights"), None);
        assert_eq!(typed(""), None);
    }
}
