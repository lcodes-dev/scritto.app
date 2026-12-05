//! Reading and writing iCalendar text (RFC 5545), the format CalDAV servers
//! keep events in. Only what Scritto shows is understood; everything else in
//! an event is kept as it was when Scritto changes it.

use jiff::civil::{Date, DateTime};
use jiff::tz::TimeZone;
use jiff::{SignedDuration, Timestamp};

/// A BEGIN:…/END:… block, such as VCALENDAR, VEVENT or VALARM.
#[derive(Debug, Clone, PartialEq)]
pub struct Component {
    pub name: String,
    pub properties: Vec<Property>,
    pub components: Vec<Component>,
}

/// One line such as `DTSTART;TZID=Europe/Rome:20261203T150000`.
#[derive(Debug, Clone, PartialEq)]
pub struct Property {
    pub name: String,
    pub parameters: Vec<(String, String)>,
    /// As written, with its escapes.
    pub value: String,
}

/// An event as the calendar shows it.
#[derive(Debug, Clone, PartialEq)]
pub struct EventFromServer {
    pub uid: String,
    pub title: String,
    pub starts_at: i64,
    pub ends_at: i64,
    pub is_all_day: bool,
    pub time_zone: String,
    pub location: String,
    pub notes: String,
    pub repeat_rule: String,
    pub repeats_until: Option<i64>,
    pub skipped_starts: Vec<i64>,
    pub is_changed_repeat: bool,
    pub alert_minutes_before: Option<i64>,
}

/// What Scritto writes for an event it made or changed.
#[derive(Debug, Clone, PartialEq)]
pub struct EventToWrite {
    pub uid: String,
    pub title: String,
    pub starts_at: i64,
    pub ends_at: i64,
    pub is_all_day: bool,
    pub location: String,
    pub notes: String,
    pub alert_minutes_before: Option<i64>,
}

pub fn parse(text: &str) -> Option<Component> {
    let mut open_components: Vec<Component> = Vec::new();
    for line in unfolded_lines(text) {
        let Some(property) = parse_property(&line) else {
            continue;
        };
        if property.name == "BEGIN" {
            open_components.push(Component {
                name: property.value.to_uppercase(),
                properties: Vec::new(),
                components: Vec::new(),
            });
        } else if property.name == "END" {
            let finished = open_components.pop()?;
            match open_components.last_mut() {
                Some(parent) => parent.components.push(finished),
                None => return Some(finished),
            }
        } else if let Some(current) = open_components.last_mut() {
            current.properties.push(property);
        }
    }
    None
}

pub fn write(component: &Component) -> String {
    let mut text = String::new();
    write_component(component, &mut text);
    text
}

/// The events in a calendar object. A repeating event changed on its own
/// days comes with those days as separate events.
pub fn events_in(calendar: &Component, local_zone: &TimeZone) -> Vec<EventFromServer> {
    let event_components: Vec<&Component> = calendar
        .components
        .iter()
        .filter(|component| component.name == "VEVENT")
        .collect();
    let changed_repeat_starts: Vec<i64> = event_components
        .iter()
        .filter_map(|component| component.property("RECURRENCE-ID"))
        .filter_map(|recurrence_id| moment(recurrence_id, local_zone).map(|moment| moment.unix_seconds))
        .collect();

    let mut events = Vec::new();
    for component in event_components {
        let Some(start) = component
            .property("DTSTART")
            .and_then(|start| moment(start, local_zone))
        else {
            continue;
        };
        let end = component
            .property("DTEND")
            .and_then(|end| moment(end, local_zone))
            .map(|end| end.unix_seconds)
            .or_else(|| {
                let duration = parse_duration(&component.property("DURATION")?.value)?;
                Some(start.unix_seconds + duration.as_secs())
            })
            .unwrap_or(if start.is_all_day {
                start.unix_seconds + 86_400
            } else {
                start.unix_seconds
            });
        let is_changed_repeat = component.property("RECURRENCE-ID").is_some();
        let repeat_rule = component.text("RRULE");
        let mut skipped_starts: Vec<i64> = component
            .properties
            .iter()
            .filter(|property| property.name == "EXDATE")
            .flat_map(|property| {
                property.value.split(',').filter_map(|value| {
                    let single = Property {
                        value: value.to_owned(),
                        ..property.clone()
                    };
                    moment(&single, local_zone).map(|moment| moment.unix_seconds)
                })
            })
            .collect();
        if !is_changed_repeat {
            skipped_starts.extend(&changed_repeat_starts);
        }
        events.push(EventFromServer {
            uid: component.text("UID"),
            title: component.text("SUMMARY"),
            starts_at: start.unix_seconds,
            ends_at: end.max(start.unix_seconds),
            is_all_day: start.is_all_day,
            time_zone: start.time_zone,
            location: component.text("LOCATION"),
            notes: component.text("DESCRIPTION"),
            repeats_until: repeats_until(&repeat_rule, local_zone),
            repeat_rule,
            skipped_starts,
            is_changed_repeat,
            alert_minutes_before: alert_minutes_before(component),
        });
    }
    events
}

/// A new calendar object, or `existing` with the event's details replaced.
pub fn calendar_text_for(event: &EventToWrite, existing: Option<&str>, now: Timestamp) -> String {
    let mut calendar = existing.and_then(parse).unwrap_or_else(|| Component {
        name: "VCALENDAR".to_owned(),
        properties: vec![
            Property::plain("VERSION", "2.0"),
            Property::plain("PRODID", "-//Scritto//Scritto//EN"),
        ],
        components: Vec::new(),
    });
    let position = calendar
        .components
        .iter()
        .position(|component| component.name == "VEVENT" && component.property("RECURRENCE-ID").is_none());
    let mut component = match position {
        Some(position) => calendar.components.remove(position),
        None => Component {
            name: "VEVENT".to_owned(),
            properties: vec![Property::plain("UID", &event.uid)],
            components: Vec::new(),
        },
    };

    component.properties.retain(|property| {
        !matches!(
            property.name.as_str(),
            "DTSTAMP" | "DTSTART" | "DTEND" | "DURATION" | "SUMMARY" | "LOCATION" | "DESCRIPTION"
        )
    });
    component
        .properties
        .push(Property::plain("DTSTAMP", &utc_text(now.as_second())));
    if event.is_all_day {
        component.properties.push(Property::date("DTSTART", event.starts_at));
        component.properties.push(Property::date("DTEND", event.ends_at));
    } else {
        component
            .properties
            .push(Property::plain("DTSTART", &utc_text(event.starts_at)));
        component
            .properties
            .push(Property::plain("DTEND", &utc_text(event.ends_at)));
    }
    component.properties.push(Property::text("SUMMARY", &event.title));
    if !event.location.is_empty() {
        component.properties.push(Property::text("LOCATION", &event.location));
    }
    if !event.notes.is_empty() {
        component.properties.push(Property::text("DESCRIPTION", &event.notes));
    }

    if alert_minutes_before(&component) != event.alert_minutes_before {
        component.components.retain(|alarm| alarm.name != "VALARM");
        if let Some(minutes) = event.alert_minutes_before {
            component.components.push(Component {
                name: "VALARM".to_owned(),
                properties: vec![
                    Property::plain("ACTION", "DISPLAY"),
                    Property::text("DESCRIPTION", &event.title),
                    Property::plain("TRIGGER", &format!("-PT{minutes}M")),
                ],
                components: Vec::new(),
            });
        }
    }
    calendar.components.insert(position.unwrap_or(0), component);
    write(&calendar)
}

impl Component {
    pub fn property(&self, name: &str) -> Option<&Property> {
        self.properties.iter().find(|property| property.name == name)
    }

    /// The property's text without its escapes, or "" when it's missing.
    pub fn text(&self, name: &str) -> String {
        self.property(name)
            .map(|property| unescape(&property.value))
            .unwrap_or_default()
    }
}

impl Property {
    fn plain(name: &str, value: &str) -> Property {
        Property {
            name: name.to_owned(),
            parameters: Vec::new(),
            value: value.to_owned(),
        }
    }

    fn text(name: &str, text: &str) -> Property {
        Property::plain(name, &escape(text))
    }

    fn date(name: &str, midnight_utc: i64) -> Property {
        let date = Timestamp::from_second(midnight_utc)
            .unwrap_or(Timestamp::UNIX_EPOCH)
            .to_zoned_datetime(TimeZone::UTC)
            .date();
        Property {
            name: name.to_owned(),
            parameters: vec![("VALUE".to_owned(), "DATE".to_owned())],
            value: date.strftime("%Y%m%d").to_string(),
        }
    }

    fn parameter(&self, name: &str) -> Option<&str> {
        self.parameters
            .iter()
            .find(|(parameter, _)| parameter.eq_ignore_ascii_case(name))
            .map(|(_, value)| value.as_str())
    }
}

struct Moment {
    unix_seconds: i64,
    is_all_day: bool,
    time_zone: String,
}

/// A DATE becomes midnight UTC of that day. A time without a zone, or with
/// a zone name Scritto doesn't know, is taken as local time.
fn moment(property: &Property, local_zone: &TimeZone) -> Option<Moment> {
    let value = property.value.trim();
    if property.parameter("VALUE") == Some("DATE") || value.len() == 8 {
        let date = Date::strptime("%Y%m%d", value).ok()?;
        return Some(Moment {
            unix_seconds: date.to_zoned_datetime(TimeZone::UTC).ok()?.timestamp().as_second(),
            is_all_day: true,
            time_zone: String::new(),
        });
    }
    if let Some(utc) = value.strip_suffix('Z') {
        let date_time = DateTime::strptime("%Y%m%dT%H%M%S", utc).ok()?;
        return Some(Moment {
            unix_seconds: date_time.to_zoned_datetime(TimeZone::UTC).ok()?.timestamp().as_second(),
            is_all_day: false,
            time_zone: String::new(),
        });
    }
    let date_time = DateTime::strptime("%Y%m%dT%H%M%S", value).ok()?;
    let named_zone = property
        .parameter("TZID")
        .and_then(|name| TimeZone::get(name.trim_matches('"')).ok().map(|zone| (name, zone)));
    let (time_zone, zone) = match named_zone {
        Some((name, zone)) => (name.trim_matches('"').to_owned(), zone),
        None => (String::new(), local_zone.clone()),
    };
    Some(Moment {
        unix_seconds: date_time.to_zoned_datetime(zone).ok()?.timestamp().as_second(),
        is_all_day: false,
        time_zone,
    })
}

/// `P1D`, `PT1H30M`, `-PT10M`.
fn parse_duration(text: &str) -> Option<SignedDuration> {
    let (sign, text) = match text.strip_prefix('-') {
        Some(rest) => (-1, rest),
        None => (1, text.strip_prefix('+').unwrap_or(text)),
    };
    let text = text.strip_prefix('P')?;
    let mut seconds = 0i64;
    let mut number = String::new();
    for character in text.chars() {
        match character {
            '0'..='9' => number.push(character),
            'T' => {}
            unit => {
                let amount: i64 = number.parse().ok()?;
                number.clear();
                seconds += amount
                    * match unit {
                        'W' => 7 * 86_400,
                        'D' => 86_400,
                        'H' => 3_600,
                        'M' => 60,
                        'S' => 1,
                        _ => return None,
                    };
            }
        }
    }
    Some(SignedDuration::from_secs(sign * seconds))
}

/// The first alarm set some time before the start.
fn alert_minutes_before(event: &Component) -> Option<i64> {
    event
        .components
        .iter()
        .filter(|component| component.name == "VALARM")
        .filter_map(|alarm| alarm.property("TRIGGER"))
        .filter(|trigger| {
            trigger.parameter("VALUE") != Some("DATE-TIME") && trigger.parameter("RELATED") != Some("END")
        })
        .filter_map(|trigger| parse_duration(&trigger.value))
        .map(|duration| -duration.as_secs() / 60)
        .find(|minutes| *minutes >= 0)
}

fn repeats_until(repeat_rule: &str, local_zone: &TimeZone) -> Option<i64> {
    let until = repeat_rule.split(';').find_map(|part| part.strip_prefix("UNTIL="))?;
    let property = Property::plain("UNTIL", until);
    moment(&property, local_zone).map(|moment| moment.unix_seconds + if moment.is_all_day { 86_399 } else { 0 })
}

fn utc_text(unix_seconds: i64) -> String {
    Timestamp::from_second(unix_seconds)
        .unwrap_or(Timestamp::UNIX_EPOCH)
        .strftime("%Y%m%dT%H%M%SZ")
        .to_string()
}

/// Lines folded over several (continuations start with a space or a tab) put back together.
fn unfolded_lines(text: &str) -> Vec<String> {
    let mut lines: Vec<String> = Vec::new();
    for raw_line in text.lines() {
        if let Some(continuation) = raw_line.strip_prefix([' ', '\t'])
            && let Some(previous) = lines.last_mut()
        {
            previous.push_str(continuation);
        } else if !raw_line.trim().is_empty() {
            lines.push(raw_line.to_owned());
        }
    }
    lines
}

fn parse_property(line: &str) -> Option<Property> {
    let mut in_quotes = false;
    let colon = line.char_indices().find_map(|(index, character)| {
        if character == '"' {
            in_quotes = !in_quotes;
        }
        (character == ':' && !in_quotes).then_some(index)
    })?;
    let (name_and_parameters, value) = (&line[..colon], &line[colon + 1..]);
    let mut parts = name_and_parameters.split(';');
    let name = parts.next()?.trim().to_uppercase();
    let parameters = parts
        .filter_map(|parameter| {
            let (key, value) = parameter.split_once('=')?;
            Some((key.trim().to_uppercase(), value.to_owned()))
        })
        .collect();
    Some(Property {
        name,
        parameters,
        value: value.to_owned(),
    })
}

fn write_component(component: &Component, text: &mut String) {
    write_line(&format!("BEGIN:{}", component.name), text);
    for property in &component.properties {
        let mut line = property.name.clone();
        for (key, value) in &property.parameters {
            line.push_str(&format!(";{key}={value}"));
        }
        line.push(':');
        line.push_str(&property.value);
        write_line(&line, text);
    }
    for child in &component.components {
        write_component(child, text);
    }
    write_line(&format!("END:{}", component.name), text);
}

/// Lines longer than 75 bytes are folded, never inside a character.
fn write_line(line: &str, text: &mut String) {
    let mut line_length = 0;
    for character in line.chars() {
        if line_length + character.len_utf8() > 75 {
            text.push_str("\r\n ");
            line_length = 1;
        }
        text.push(character);
        line_length += character.len_utf8();
    }
    text.push_str("\r\n");
}

fn escape(text: &str) -> String {
    text.replace('\\', "\\\\")
        .replace(';', "\\;")
        .replace(',', "\\,")
        .replace('\n', "\\n")
}

fn unescape(value: &str) -> String {
    let mut text = String::new();
    let mut characters = value.chars();
    while let Some(character) = characters.next() {
        if character == '\\' {
            match characters.next() {
                Some('n' | 'N') => text.push('\n'),
                Some(escaped) => text.push(escaped),
                None => {}
            }
        } else {
            text.push(character);
        }
    }
    text
}

/// Midnight UTC of `date`, as all-day events keep their days.
pub fn all_day_seconds(date: Date) -> i64 {
    date.to_zoned_datetime(TimeZone::UTC)
        .map(|midnight| midnight.timestamp().as_second())
        .unwrap_or_default()
}

/// The day an all-day time stands for.
pub fn all_day_date(seconds: i64) -> Date {
    Timestamp::from_second(seconds)
        .unwrap_or(Timestamp::UNIX_EPOCH)
        .to_zoned_datetime(TimeZone::UTC)
        .date()
}

#[cfg(test)]
mod tests {
    use super::*;

    const ROME_EVENT: &str = "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//Other app//EN\r\n\
BEGIN:VEVENT\r\nUID:call-with-kiko\r\nDTSTART;TZID=Europe/Rome:20261203T150000\r\n\
DTEND;TZID=Europe/Rome:20261203T154500\r\nSUMMARY:Call with Kiko\\, phase 2\r\n\
LOCATION:Google Meet\r\nDESCRIPTION:Launch date\\nPrice lists\r\nATTENDEE;CN=Anna:mailto:anna@kiko.example\r\n\
BEGIN:VALARM\r\nACTION:DISPLAY\r\nTRIGGER:-PT10M\r\nEND:VALARM\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n";

    fn rome() -> TimeZone {
        TimeZone::get("Europe/Rome").unwrap()
    }

    fn seconds(text: &str) -> i64 {
        text.parse::<jiff::ZonedDateTime>().unwrap().timestamp().as_second()
    }

    #[test]
    fn an_event_is_read_with_its_zone_text_and_alert() {
        let calendar = parse(ROME_EVENT).unwrap();
        let events = events_in(&calendar, &TimeZone::UTC);
        assert_eq!(events.len(), 1);
        let event = &events[0];
        assert_eq!(event.title, "Call with Kiko, phase 2");
        assert_eq!(event.notes, "Launch date\nPrice lists");
        assert_eq!(event.starts_at, seconds("2026-12-03T15:00:00[Europe/Rome]"));
        assert_eq!(event.ends_at - event.starts_at, 45 * 60);
        assert_eq!(event.time_zone, "Europe/Rome");
        assert_eq!(event.alert_minutes_before, Some(10));
        assert!(!event.is_all_day);
    }

    #[test]
    fn all_day_events_last_until_the_day_after_by_default() {
        let calendar =
            parse("BEGIN:VCALENDAR\nBEGIN:VEVENT\nUID:x\nDTSTART;VALUE=DATE:20261208\nSUMMARY:Holiday\nEND:VEVENT\nEND:VCALENDAR\n")
                .unwrap();
        let event = &events_in(&calendar, &rome())[0];
        assert!(event.is_all_day);
        assert_eq!(all_day_date(event.starts_at).to_string(), "2026-12-08");
        assert_eq!(all_day_date(event.ends_at).to_string(), "2026-12-09");
    }

    #[test]
    fn repeats_changed_on_their_own_are_skipped_in_the_series() {
        let text = "BEGIN:VCALENDAR\nBEGIN:VEVENT\nUID:gym\nDTSTART:20261130T180000Z\nDURATION:PT1H\n\
RRULE:FREQ=WEEKLY;BYDAY=MO,TH;UNTIL=20261231T235959Z\nEXDATE:20261207T180000Z\nSUMMARY:Gym\nEND:VEVENT\n\
BEGIN:VEVENT\nUID:gym\nRECURRENCE-ID:20261203T180000Z\nDTSTART:20261203T190000Z\nDTEND:20261203T200000Z\n\
SUMMARY:Gym later\nEND:VEVENT\nEND:VCALENDAR\n";
        let events = events_in(&parse(text).unwrap(), &TimeZone::UTC);
        let series = &events[0];
        assert_eq!(series.repeat_rule, "FREQ=WEEKLY;BYDAY=MO,TH;UNTIL=20261231T235959Z");
        assert_eq!(series.repeats_until, Some(seconds("2026-12-31T23:59:59[UTC]")));
        assert_eq!(
            series.skipped_starts,
            vec![seconds("2026-12-07T18:00:00[UTC]"), seconds("2026-12-03T18:00:00[UTC]")]
        );
        assert!(events[1].is_changed_repeat);
        assert_eq!(events[1].title, "Gym later");
    }

    #[test]
    fn changing_an_event_keeps_what_scritto_does_not_show() {
        let changed = calendar_text_for(
            &EventToWrite {
                uid: "call-with-kiko".to_owned(),
                title: "Call with Kiko".to_owned(),
                starts_at: seconds("2026-12-04T09:00:00[UTC]"),
                ends_at: seconds("2026-12-04T09:30:00[UTC]"),
                is_all_day: false,
                location: String::new(),
                notes: "Launch date".to_owned(),
                alert_minutes_before: Some(10),
            },
            Some(ROME_EVENT),
            Timestamp::from_second(seconds("2026-12-03T10:00:00[UTC]")).unwrap(),
        );
        assert!(changed.contains("ATTENDEE;CN=Anna:mailto:anna@kiko.example\r\n"));
        assert!(changed.contains("DTSTART:20261204T090000Z\r\n"));
        assert!(changed.contains("PRODID:-//Other app//EN"));
        assert!(!changed.contains("LOCATION"));
        assert_eq!(changed.matches("BEGIN:VALARM").count(), 1);
        let event = &events_in(&parse(&changed).unwrap(), &TimeZone::UTC)[0];
        assert_eq!(event.title, "Call with Kiko");
        assert_eq!(event.ends_at - event.starts_at, 30 * 60);
    }

    #[test]
    fn long_lines_are_folded_and_read_back_whole() {
        let title = "A very long event title that goes on and on, past the seventy-five bytes a line may have";
        let text = calendar_text_for(
            &EventToWrite {
                uid: "long".to_owned(),
                title: title.to_owned(),
                starts_at: all_day_seconds("2026-12-08".parse().unwrap()),
                ends_at: all_day_seconds("2026-12-09".parse().unwrap()),
                is_all_day: true,
                location: String::new(),
                notes: String::new(),
                alert_minutes_before: None,
            },
            None,
            Timestamp::UNIX_EPOCH,
        );
        assert!(text.lines().all(|line| line.len() <= 75));
        assert!(text.contains("DTSTART;VALUE=DATE:20261208"));
        let event = &events_in(&parse(&text).unwrap(), &TimeZone::UTC)[0];
        assert_eq!(event.title, title);
        assert!(event.is_all_day);
    }
}
