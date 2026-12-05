use jiff::civil::Date;
use jiff::{Timestamp, ZonedDateTime};

const MONTH_NAMES: [&str; 12] = [
    "January",
    "February",
    "March",
    "April",
    "May",
    "June",
    "July",
    "August",
    "September",
    "October",
    "November",
    "December",
];

pub fn local_time(unix_seconds: i64, now: &ZonedDateTime) -> ZonedDateTime {
    Timestamp::from_second(unix_seconds)
        .unwrap_or(Timestamp::UNIX_EPOCH)
        .to_zoned_datetime(now.time_zone().clone())
}

/// "09:41" today, "Yesterday", "Mon" this week, "14 Mar" this year, "14 Mar 2025" before.
pub fn short_time_label(unix_seconds: i64, now: &ZonedDateTime) -> String {
    let moment = local_time(unix_seconds, now);
    let days_ago = days_between(moment.date(), now.date());
    if days_ago <= 0 {
        moment.strftime("%H:%M").to_string()
    } else if days_ago == 1 {
        "Yesterday".to_owned()
    } else if days_ago < 7 {
        moment.strftime("%a").to_string()
    } else if moment.year() == now.year() {
        moment.strftime("%-d %b").to_string()
    } else {
        moment.strftime("%-d %b %Y").to_string()
    }
}

/// "Thursday 3 December 2026, 09:41"
pub fn full_time_label(unix_seconds: i64, now: &ZonedDateTime) -> String {
    local_time(unix_seconds, now)
        .strftime("%A %-d %B %Y, %H:%M")
        .to_string()
}

/// The group a list row falls in: "Today", "Yesterday", "Earlier this week",
/// then one group per month ("November", "November 2025").
pub fn day_section_label(unix_seconds: i64, now: &ZonedDateTime) -> String {
    let moment = local_time(unix_seconds, now);
    let days_ago = days_between(moment.date(), now.date());
    if days_ago <= 0 {
        "Today".to_owned()
    } else if days_ago == 1 {
        "Yesterday".to_owned()
    } else if days_ago < 7 {
        "Earlier this week".to_owned()
    } else {
        let month_name = MONTH_NAMES[moment.month() as usize - 1];
        if moment.year() == now.year() {
            month_name.to_owned()
        } else {
            format!("{month_name} {}", moment.year())
        }
    }
}

/// "Thursday 3 December"
pub fn long_date_label(now: &ZonedDateTime) -> String {
    now.strftime("%A %-d %B").to_string()
}

/// "Today, 18:00", "Tomorrow, 09:00", "Sat 5 Dec, 09:00", "Tue 5 Jan 2027, 12:00".
pub fn later_label(moment: &ZonedDateTime, now: &ZonedDateTime) -> String {
    let moment = moment.with_time_zone(now.time_zone().clone());
    let day = match days_between(now.date(), moment.date()) {
        0 => "Today".to_owned(),
        1 => "Tomorrow".to_owned(),
        _ if moment.year() == now.year() => moment.strftime("%a %-d %b").to_string(),
        _ => moment.strftime("%a %-d %b %Y").to_string(),
    };
    format!("{day}, {}", moment.strftime("%H:%M"))
}

fn days_between(earlier: Date, later: Date) -> i64 {
    (later - earlier).get_days() as i64
}

#[cfg(test)]
mod tests {
    use super::*;

    fn thursday_morning() -> ZonedDateTime {
        "2026-12-03T10:15:00[Europe/Rome]".parse().unwrap()
    }

    fn seconds(text: &str) -> i64 {
        text.parse::<ZonedDateTime>().unwrap().timestamp().as_second()
    }

    #[test]
    fn short_labels_get_less_precise_as_mail_gets_older() {
        let now = thursday_morning();
        assert_eq!(
            short_time_label(seconds("2026-12-03T09:41:00[Europe/Rome]"), &now),
            "09:41"
        );
        assert_eq!(
            short_time_label(seconds("2026-12-02T22:00:00[Europe/Rome]"), &now),
            "Yesterday"
        );
        assert_eq!(
            short_time_label(seconds("2026-11-30T08:00:00[Europe/Rome]"), &now),
            "Mon"
        );
        assert_eq!(
            short_time_label(seconds("2026-03-14T08:00:00[Europe/Rome]"), &now),
            "14 Mar"
        );
        assert_eq!(
            short_time_label(seconds("2025-03-14T08:00:00[Europe/Rome]"), &now),
            "14 Mar 2025"
        );
    }

    #[test]
    fn day_sections_group_recent_days_then_months() {
        let now = thursday_morning();
        assert_eq!(
            day_section_label(seconds("2026-12-03T07:00:00[Europe/Rome]"), &now),
            "Today"
        );
        assert_eq!(
            day_section_label(seconds("2026-12-02T07:00:00[Europe/Rome]"), &now),
            "Yesterday"
        );
        assert_eq!(
            day_section_label(seconds("2026-11-29T07:00:00[Europe/Rome]"), &now),
            "Earlier this week"
        );
        assert_eq!(
            day_section_label(seconds("2026-11-02T07:00:00[Europe/Rome]"), &now),
            "November"
        );
        assert_eq!(
            day_section_label(seconds("2025-11-02T07:00:00[Europe/Rome]"), &now),
            "November 2025"
        );
    }

    #[test]
    fn long_date_names_the_weekday_day_and_month() {
        assert_eq!(long_date_label(&thursday_morning()), "Thursday 3 December");
    }
}
