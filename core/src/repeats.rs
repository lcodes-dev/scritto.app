//! The days a repeating event happens on, from its RRULE (RFC 5545 3.3.10).
//! Daily, weekly, monthly and yearly repeats with an interval, a count or an
//! end, weekdays, days of the month and months are understood. A rule with
//! other parts shows only the first time.

use jiff::civil::{Date, Weekday};
use jiff::tz::TimeZone;
use jiff::{Timestamp, ToSpan};

use crate::icalendar::{all_day_date, all_day_seconds};

/// How far a repeat is followed before giving up, in periods.
const MOST_PERIODS: i64 = 20_000;

pub struct RepeatingEvent<'a> {
    pub starts_at: i64,
    pub is_all_day: bool,
    /// The zone the repeats keep their time of day in.
    pub time_zone: &'a TimeZone,
    pub repeat_rule: &'a str,
    pub skipped_starts: &'a [i64],
}

struct Rule {
    frequency: Frequency,
    interval: i64,
    count: Option<i64>,
    until: Option<i64>,
    weekdays: Vec<(i8, Weekday)>,
    month_days: Vec<i8>,
    months: Vec<i8>,
}

#[derive(Clone, Copy, PartialEq)]
enum Frequency {
    Daily,
    Weekly,
    Monthly,
    Yearly,
}

/// The starts of the times the event happens from `from` (inclusive) to `until` (exclusive).
pub fn starts_between(event: &RepeatingEvent, from: i64, until: i64) -> Vec<i64> {
    let Some(rule) = parse_rule(event.repeat_rule) else {
        return if (from..until).contains(&event.starts_at) {
            vec![event.starts_at]
        } else {
            Vec::new()
        };
    };
    let first = if event.is_all_day {
        all_day_date(event.starts_at).to_datetime(jiff::civil::Time::midnight())
    } else {
        Timestamp::from_second(event.starts_at)
            .unwrap_or(Timestamp::UNIX_EPOCH)
            .to_zoned_datetime(event.time_zone.clone())
            .datetime()
    };
    let first_day = first.date();

    let mut starts = Vec::new();
    let mut happened = 0;
    for period in 0..MOST_PERIODS {
        let Some(days) = days_in_period(&rule, first_day, period * rule.interval) else {
            break;
        };
        for day in days {
            let start = if event.is_all_day {
                all_day_seconds(day)
            } else {
                match day.to_datetime(first.time()).to_zoned_datetime(event.time_zone.clone()) {
                    Ok(start) => start.timestamp().as_second(),
                    Err(_) => continue,
                }
            };
            if start < event.starts_at {
                continue;
            }
            happened += 1;
            let past_the_count = rule.count.is_some_and(|count| happened > count);
            let past_the_end = rule.until.is_some_and(|rule_until| start > rule_until);
            if past_the_count || past_the_end || start >= until {
                return starts;
            }
            if start >= from && !event.skipped_starts.contains(&start) {
                starts.push(start);
            }
        }
    }
    starts
}

fn parse_rule(text: &str) -> Option<Rule> {
    let mut rule = Rule {
        frequency: Frequency::Daily,
        interval: 1,
        count: None,
        until: None,
        weekdays: Vec::new(),
        month_days: Vec::new(),
        months: Vec::new(),
    };
    let mut has_frequency = false;
    for part in text.split(';').filter(|part| !part.is_empty()) {
        let (key, value) = part.split_once('=')?;
        match key.to_uppercase().as_str() {
            "FREQ" => {
                has_frequency = true;
                rule.frequency = match value.to_uppercase().as_str() {
                    "DAILY" => Frequency::Daily,
                    "WEEKLY" => Frequency::Weekly,
                    "MONTHLY" => Frequency::Monthly,
                    "YEARLY" => Frequency::Yearly,
                    _ => return None,
                };
            }
            "INTERVAL" => rule.interval = value.parse().ok().filter(|interval| *interval > 0)?,
            "COUNT" => rule.count = Some(value.parse().ok()?),
            "UNTIL" => rule.until = until_seconds(value),
            "BYDAY" => {
                rule.weekdays = value.split(',').map(nth_weekday).collect::<Option<Vec<_>>>()?;
            }
            "BYMONTHDAY" => {
                rule.month_days = value
                    .split(',')
                    .map(|day| day.parse().ok())
                    .collect::<Option<Vec<_>>>()?;
            }
            "BYMONTH" => {
                rule.months = value
                    .split(',')
                    .map(|month| month.parse().ok())
                    .collect::<Option<Vec<_>>>()?;
            }
            "WKST" => {}
            _ => return None,
        }
    }
    has_frequency.then_some(rule)
}

/// The days of one period (a day, a week, a month or a year) `steps` periods
/// after the first, in order. None once the dates run out.
fn days_in_period(rule: &Rule, first_day: Date, steps: i64) -> Option<Vec<Date>> {
    let days = match rule.frequency {
        Frequency::Daily => vec![first_day.checked_add(steps.days()).ok()?],
        Frequency::Weekly => {
            let monday = first_day
                .checked_sub((first_day.weekday().to_monday_zero_offset() as i64).days())
                .ok()?
                .checked_add((steps * 7).days())
                .ok()?;
            let weekdays: Vec<Weekday> = if rule.weekdays.is_empty() {
                vec![first_day.weekday()]
            } else {
                rule.weekdays.iter().map(|(_, weekday)| *weekday).collect()
            };
            let mut days: Vec<Date> = weekdays
                .iter()
                .filter_map(|weekday| monday.checked_add((weekday.to_monday_zero_offset() as i64).days()).ok())
                .collect();
            days.sort();
            days
        }
        Frequency::Monthly => {
            let month_start = first_day.first_of_month().checked_add(steps.months()).ok()?;
            days_in_month(rule, month_start, first_day.day())
        }
        Frequency::Yearly => {
            let year_start = first_day.first_of_year().checked_add(steps.years()).ok()?;
            let months = if rule.months.is_empty() {
                vec![first_day.month()]
            } else {
                rule.months.clone()
            };
            months
                .iter()
                .filter_map(|month| Date::new(year_start.year(), *month, 1).ok())
                .flat_map(|month_start| days_in_month(rule, month_start, first_day.day()))
                .collect()
        }
    };
    Some(days)
}

/// The days of the month a rule picks, or `usual_day` (skipped where the month is too short).
fn days_in_month(rule: &Rule, month_start: Date, usual_day: i8) -> Vec<Date> {
    let days_in_month = month_start.days_in_month();
    let mut days: Vec<Date> = Vec::new();
    for month_day in &rule.month_days {
        let day = if *month_day < 0 {
            days_in_month + month_day + 1
        } else {
            *month_day
        };
        days.extend(month_start.with().day(day).build().ok().filter(|_| day >= 1));
    }
    for (nth, weekday) in &rule.weekdays {
        let matching: Vec<Date> = (1..=days_in_month)
            .filter_map(|day| month_start.with().day(day).build().ok())
            .filter(|day| day.weekday() == *weekday)
            .collect();
        match *nth {
            0 => days.extend(matching),
            nth if nth > 0 => days.extend(matching.get(nth as usize - 1)),
            nth => days.extend(
                matching
                    .len()
                    .checked_sub((-nth) as usize)
                    .and_then(|index| matching.get(index)),
            ),
        }
    }
    if rule.month_days.is_empty() && rule.weekdays.is_empty() && usual_day <= days_in_month {
        days.extend(month_start.with().day(usual_day).build().ok());
    }
    days.sort();
    days.dedup();
    days
}

/// `MO`, `2MO` (the second Monday), `-1FR` (the last Friday).
fn nth_weekday(text: &str) -> Option<(i8, Weekday)> {
    let split = text.len().checked_sub(2)?;
    let (nth, day) = text.split_at(split);
    let weekday = match day.to_uppercase().as_str() {
        "MO" => Weekday::Monday,
        "TU" => Weekday::Tuesday,
        "WE" => Weekday::Wednesday,
        "TH" => Weekday::Thursday,
        "FR" => Weekday::Friday,
        "SA" => Weekday::Saturday,
        "SU" => Weekday::Sunday,
        _ => return None,
    };
    let nth = if nth.is_empty() { 0 } else { nth.parse().ok()? };
    Some((nth, weekday))
}

fn until_seconds(value: &str) -> Option<i64> {
    if value.len() == 8 {
        let date = Date::strptime("%Y%m%d", value).ok()?;
        return Some(all_day_seconds(date) + 86_399);
    }
    let date_time = jiff::civil::DateTime::strptime("%Y%m%dT%H%M%S", value.trim_end_matches('Z')).ok()?;
    Some(date_time.to_zoned_datetime(TimeZone::UTC).ok()?.timestamp().as_second())
}

/// "Every week on Mon and Thu", "Every day", "Every 2 months".
pub fn repeat_label(repeat_rule: &str) -> String {
    let Some(rule) = parse_rule(repeat_rule) else {
        return if repeat_rule.is_empty() {
            String::new()
        } else {
            "Repeats".to_owned()
        };
    };
    let unit = match rule.frequency {
        Frequency::Daily => "day",
        Frequency::Weekly => "week",
        Frequency::Monthly => "month",
        Frequency::Yearly => "year",
    };
    let mut label = if rule.interval == 1 {
        format!("Every {unit}")
    } else {
        format!("Every {} {unit}s", rule.interval)
    };
    if rule.frequency == Frequency::Weekly && !rule.weekdays.is_empty() {
        let names: Vec<&str> = rule
            .weekdays
            .iter()
            .map(|(_, weekday)| short_weekday_name(*weekday))
            .collect();
        label.push_str(&format!(" on {}", names.join(" and ")));
    }
    label
}

fn short_weekday_name(weekday: Weekday) -> &'static str {
    match weekday {
        Weekday::Monday => "Mon",
        Weekday::Tuesday => "Tue",
        Weekday::Wednesday => "Wed",
        Weekday::Thursday => "Thu",
        Weekday::Friday => "Fri",
        Weekday::Saturday => "Sat",
        Weekday::Sunday => "Sun",
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    fn seconds(text: &str) -> i64 {
        text.parse::<jiff::ZonedDateTime>().unwrap().timestamp().as_second()
    }

    fn starts(rule: &str, first: &str, from: &str, until: &str, skipped: &[i64]) -> Vec<String> {
        let rome = TimeZone::get("Europe/Rome").unwrap();
        let event = RepeatingEvent {
            starts_at: seconds(first),
            is_all_day: false,
            time_zone: &rome,
            repeat_rule: rule,
            skipped_starts: skipped,
        };
        starts_between(&event, seconds(from), seconds(until))
            .into_iter()
            .map(|start| {
                Timestamp::from_second(start)
                    .unwrap()
                    .to_zoned_datetime(rome.clone())
                    .strftime("%a %-d %b %H:%M")
                    .to_string()
            })
            .collect()
    }

    #[test]
    fn weekly_repeats_fall_on_the_chosen_weekdays_at_the_same_local_time() {
        assert_eq!(
            starts(
                "FREQ=WEEKLY;BYDAY=MO,TH",
                "2026-03-23T19:00:00[Europe/Rome]",
                "2026-03-26T00:00:00[Europe/Rome]",
                "2026-04-03T00:00:00[Europe/Rome]",
                &[],
            ),
            ["Thu 26 Mar 19:00", "Mon 30 Mar 19:00", "Thu 2 Apr 19:00"]
        );
    }

    #[test]
    fn counts_ends_and_skipped_days_stop_or_drop_repeats() {
        let first = "2026-12-01T09:00:00[Europe/Rome]";
        let from = "2026-12-01T00:00:00[Europe/Rome]";
        let until = "2027-01-01T00:00:00[Europe/Rome]";
        assert_eq!(starts("FREQ=DAILY;COUNT=3", first, from, until, &[]).len(), 3);
        assert_eq!(
            starts("FREQ=DAILY;INTERVAL=2;UNTIL=20261205T235959Z", first, from, until, &[]),
            ["Tue 1 Dec 09:00", "Thu 3 Dec 09:00", "Sat 5 Dec 09:00"]
        );
        let skipped = [seconds("2026-12-02T09:00:00[Europe/Rome]")];
        assert_eq!(
            starts("FREQ=DAILY;COUNT=3", first, from, until, &skipped),
            ["Tue 1 Dec 09:00", "Thu 3 Dec 09:00"]
        );
    }

    #[test]
    fn monthly_repeats_find_nth_weekdays_and_skip_short_months() {
        let from = "2026-01-01T00:00:00[Europe/Rome]";
        let until = "2026-05-01T00:00:00[Europe/Rome]";
        assert_eq!(
            starts(
                "FREQ=MONTHLY;BYDAY=-1FR",
                "2026-01-30T10:00:00[Europe/Rome]",
                from,
                until,
                &[]
            ),
            [
                "Fri 30 Jan 10:00",
                "Fri 27 Feb 10:00",
                "Fri 27 Mar 10:00",
                "Fri 24 Apr 10:00"
            ]
        );
        assert_eq!(
            starts("FREQ=MONTHLY", "2026-01-31T10:00:00[Europe/Rome]", from, until, &[]),
            ["Sat 31 Jan 10:00", "Tue 31 Mar 10:00"]
        );
    }

    #[test]
    fn rules_with_unknown_parts_show_only_the_first_time() {
        assert_eq!(
            starts(
                "FREQ=DAILY;BYHOUR=9,17",
                "2026-12-01T09:00:00[Europe/Rome]",
                "2026-12-01T00:00:00[Europe/Rome]",
                "2026-12-31T00:00:00[Europe/Rome]",
                &[],
            ),
            ["Tue 1 Dec 09:00"]
        );
    }

    #[test]
    fn labels_say_how_often_in_words() {
        assert_eq!(repeat_label("FREQ=WEEKLY;BYDAY=MO,TH"), "Every week on Mon and Thu");
        assert_eq!(repeat_label("FREQ=MONTHLY;INTERVAL=2"), "Every 2 months");
        assert_eq!(repeat_label(""), "");
    }
}
