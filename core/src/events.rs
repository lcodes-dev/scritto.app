// One event: reading it for the event panel, adding, Block time and saving.
// Times are typed as local "15:00" on a day; all-day events keep midnight UTC.
use anyhow::{Result, bail};
use jiff::civil::{Date, Time};
use jiff::{ToSpan, ZonedDateTime};
use rusqlite::{Connection, OptionalExtension, params};
use serde::{Deserialize, Serialize};
use ts_rs::TS;
use ulid::Ulid;

use crate::calendar::{CalendarChoice, add_calendar_on_this_computer, read_calendar_choices};
use crate::icalendar::{all_day_date, all_day_seconds};
use crate::invitations::EventFromInvitation;
use crate::repeats::repeat_label;
use crate::time_labels::{day_label, local_time};
use crate::todos::{SourceEmail, read_source_email};

/// An event as the event panel shows and edits it.
#[derive(Debug, Clone, PartialEq, Serialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct EventDetail {
    pub event_id: String,
    pub calendar_id: String,
    pub calendar_name: String,
    pub colour: String,
    pub title: String,
    pub day: String,
    pub day_label: String,
    /// "15:00"
    pub starts: String,
    pub ends: String,
    pub is_all_day: bool,
    pub location: String,
    pub notes: String,
    #[ts(type = "number | null")]
    pub alert_minutes_before: Option<i64>,
    pub repeat_label: String,
    /// Read-only calendars and repeating events are changed in the app they come from.
    pub can_be_changed: bool,
    pub source_email: Option<SourceEmail>,
    pub todo: Option<EventTodo>,
    pub calendars: Vec<CalendarChoice>,
}

#[derive(Debug, Clone, PartialEq, Serialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct EventTodo {
    pub todo_id: String,
    pub title: String,
    pub is_done: bool,
}

#[derive(Debug, Clone, PartialEq, Deserialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct EventChanges {
    pub calendar_id: String,
    pub title: String,
    pub day: String,
    pub starts: String,
    pub ends: String,
    pub is_all_day: bool,
    pub location: String,
    pub notes: String,
    #[ts(type = "number | null")]
    pub alert_minutes_before: Option<i64>,
}

#[derive(Debug, Clone, PartialEq, Deserialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct NewEvent {
    pub title: String,
    pub day: String,
    /// "15:00", or empty for an all-day event.
    pub starts: String,
    pub from_message_id: Option<String>,
}

pub fn read_event_detail(connection: &Connection, event_id: &str, now: &ZonedDateTime) -> Result<Option<EventDetail>> {
    let event = connection
        .query_row(
            "SELECT events.calendar_id, calendars.name, calendars.colour, events.title, events.starts_at,
                    events.ends_at, events.is_all_day, events.location, events.notes, events.alert_minutes_before,
                    events.repeat_rule, events.is_changed_repeat, calendars.is_read_only, events.from_message_id,
                    events.todo_id
             FROM events JOIN calendars ON calendars.id = events.calendar_id
             WHERE events.id = ?1 AND events.deleted_at IS NULL",
            params![event_id],
            |row| {
                let starts_at: i64 = row.get(4)?;
                let ends_at: i64 = row.get(5)?;
                let is_all_day: bool = row.get(6)?;
                let repeat_rule: String = row.get(10)?;
                let is_changed_repeat: bool = row.get(11)?;
                let is_read_only: bool = row.get(12)?;
                let day = if is_all_day {
                    all_day_date(starts_at)
                } else {
                    local_time(starts_at, now).date()
                };
                Ok((
                    EventDetail {
                        event_id: event_id.to_owned(),
                        calendar_id: row.get(0)?,
                        calendar_name: row.get(1)?,
                        colour: row.get(2)?,
                        title: row.get(3)?,
                        day: day.to_string(),
                        day_label: day_label(day, now.date()),
                        starts: local_time(starts_at, now).strftime("%H:%M").to_string(),
                        ends: local_time(ends_at, now).strftime("%H:%M").to_string(),
                        is_all_day,
                        location: row.get(7)?,
                        notes: row.get(8)?,
                        alert_minutes_before: row.get(9)?,
                        repeat_label: if is_changed_repeat {
                            "Changed on this day only".to_owned()
                        } else {
                            repeat_label(&repeat_rule)
                        },
                        can_be_changed: !is_read_only && repeat_rule.is_empty() && !is_changed_repeat,
                        source_email: None,
                        todo: None,
                        calendars: Vec::new(),
                    },
                    row.get::<_, Option<String>>(13)?,
                    row.get::<_, Option<String>>(14)?,
                ))
            },
        )
        .optional()?;
    let Some((mut detail, from_message_id, todo_id)) = event else {
        return Ok(None);
    };
    if let Some(message_id) = from_message_id {
        detail.source_email = read_source_email(connection, &message_id, now)?;
    }
    if let Some(todo_id) = todo_id {
        detail.todo = connection
            .query_row(
                "SELECT title, done_at IS NOT NULL FROM todos WHERE id = ?1 AND deleted_at IS NULL",
                params![todo_id],
                |row| {
                    Ok(EventTodo {
                        todo_id: todo_id.clone(),
                        title: row.get(0)?,
                        is_done: row.get(1)?,
                    })
                },
            )
            .optional()?;
    }
    detail.calendars = read_calendar_choices(connection)?
        .into_iter()
        .filter(|calendar| !calendar.is_read_only)
        .collect();
    Ok(Some(detail))
}

/// Adds an event to the first calendar that can take one (made on this
/// computer when there is none yet) and returns its id.
pub fn add_event(connection: &Connection, new_event: &NewEvent, now: &ZonedDateTime) -> Result<String> {
    let day: Date = new_event.day.parse()?;
    let is_all_day = new_event.starts.is_empty();
    let (starts_at, ends_at) = if is_all_day {
        (all_day_seconds(day), all_day_seconds(day.checked_add(1.day())?))
    } else {
        let starts_at = local_moment(day, &new_event.starts, now)?;
        (starts_at, starts_at + 3_600)
    };
    let calendar_id = calendar_for_new_events(connection)?;
    insert_event(
        connection,
        &calendar_id,
        &new_event.title,
        starts_at,
        ends_at,
        is_all_day,
        new_event.from_message_id.as_deref(),
        None,
    )
}

/// Puts an hour for the to-do in the calendar: on its day at 9:00, or today
/// at the next full hour.
pub fn block_time_for_todo(connection: &Connection, todo_id: &str, now: &ZonedDateTime) -> Result<String> {
    let (title, due_on): (String, Option<String>) = connection.query_row(
        "SELECT title, due_on FROM todos WHERE id = ?1",
        params![todo_id],
        |row| Ok((row.get(0)?, row.get(1)?)),
    )?;
    let day: Date = due_on.and_then(|day| day.parse().ok()).unwrap_or(now.date());
    let hour = if day == now.date() { (now.hour() + 1).min(23) } else { 9 };
    let start = local_moment(day, &format!("{hour:02}:00"), now)?;
    let calendar_id = calendar_for_new_events(connection)?;
    insert_event(
        connection,
        &calendar_id,
        &title,
        start,
        start + 3_600,
        false,
        None,
        Some(todo_id),
    )
}

#[allow(clippy::too_many_arguments)]
fn insert_event(
    connection: &Connection,
    calendar_id: &str,
    title: &str,
    starts_at: i64,
    ends_at: i64,
    is_all_day: bool,
    from_message_id: Option<&str>,
    todo_id: Option<&str>,
) -> Result<String> {
    let event_id = Ulid::generate().to_string();
    connection.execute(
        "INSERT INTO events (id, calendar_id, uid, title, starts_at, ends_at, is_all_day, from_message_id, todo_id,
                             needs_upload, updated_at)
         VALUES (?1, ?2, ?3, ?4, ?5, ?6, ?7, ?8, ?9,
                 (SELECT calendar_account_id IS NOT NULL FROM calendars WHERE id = ?2), unixepoch())",
        params![
            event_id,
            calendar_id,
            format!("{}@scritto.app", event_id.to_lowercase()),
            title.trim(),
            starts_at,
            ends_at,
            is_all_day,
            from_message_id,
            todo_id
        ],
    )?;
    Ok(event_id)
}

pub fn insert_event_from_invitation(connection: &Connection, invitation: &EventFromInvitation) -> Result<String> {
    let calendar_id = calendar_for_new_events(connection)?;
    let event_id = Ulid::generate().to_string();
    connection.execute(
        "INSERT INTO events (id, calendar_id, uid, title, starts_at, ends_at, is_all_day, location, from_message_id,
                             needs_upload, updated_at)
         VALUES (?1, ?2, ?3, ?4, ?5, ?6, ?7, ?8, ?9,
                 (SELECT calendar_account_id IS NOT NULL FROM calendars WHERE id = ?2), unixepoch())",
        params![
            event_id,
            calendar_id,
            invitation.uid,
            invitation.title,
            invitation.starts_at,
            invitation.ends_at,
            invitation.is_all_day,
            invitation.location,
            invitation.message_id
        ],
    )?;
    Ok(event_id)
}

fn calendar_for_new_events(connection: &Connection) -> Result<String> {
    let writable: Option<String> = connection
        .query_row(
            "SELECT id FROM calendars WHERE NOT is_read_only ORDER BY created_at LIMIT 1",
            [],
            |row| row.get(0),
        )
        .optional()?;
    match writable {
        Some(calendar_id) => Ok(calendar_id),
        None => add_calendar_on_this_computer(connection, "Calendar", None),
    }
}

/// `starts` and `ends` are local times; an end before the start is on the next day.
pub fn save_event(connection: &Connection, event_id: &str, changes: &EventChanges, now: &ZonedDateTime) -> Result<()> {
    let (old_calendar_id, old_length): (String, i64) = connection.query_row(
        "SELECT calendar_id, ends_at - starts_at FROM events WHERE id = ?1",
        params![event_id],
        |row| Ok((row.get(0)?, row.get(1)?)),
    )?;
    let day: Date = changes.day.parse()?;
    let (starts_at, ends_at) = if changes.is_all_day {
        let starts_at = all_day_seconds(day);
        let days = (old_length / 86_400).max(1);
        (starts_at, starts_at + days * 86_400)
    } else {
        let starts_at = local_moment(day, &changes.starts, now)?;
        let mut ends_at = local_moment(day, &changes.ends, now)?;
        if ends_at <= starts_at {
            ends_at += 86_400;
        }
        (starts_at, ends_at)
    };

    if changes.calendar_id != old_calendar_id {
        leave_a_deletion_for_the_old_calendar(connection, event_id)?;
    }
    connection.execute(
        "UPDATE events SET calendar_id = ?2, title = ?3, starts_at = ?4, ends_at = ?5, is_all_day = ?6,
                           time_zone = '', location = ?7, notes = ?8, alert_minutes_before = ?9,
                           needs_upload = (SELECT calendar_account_id IS NOT NULL FROM calendars WHERE id = ?2),
                           updated_at = unixepoch()
         WHERE id = ?1",
        params![
            event_id,
            changes.calendar_id,
            changes.title.trim(),
            starts_at,
            ends_at,
            changes.is_all_day,
            changes.location.trim(),
            changes.notes,
            changes.alert_minutes_before
        ],
    )?;
    Ok(())
}

/// An event moved to another calendar is removed from the server it was on,
/// and added to the new calendar's as a new event.
fn leave_a_deletion_for_the_old_calendar(connection: &Connection, event_id: &str) -> Result<()> {
    connection.execute(
        "INSERT INTO events (id, calendar_id, uid, title, starts_at, ends_at, remote_address, remote_etag,
                             needs_upload, deleted_at, updated_at)
         SELECT ?2, calendar_id, uid, title, starts_at, ends_at, remote_address, remote_etag, 1, 0, unixepoch()
         FROM events WHERE id = ?1 AND remote_address IS NOT NULL",
        params![event_id, Ulid::generate().to_string()],
    )?;
    connection.execute(
        "UPDATE events SET remote_address = NULL, remote_etag = NULL, ical_text = '' WHERE id = ?1",
        params![event_id],
    )?;
    Ok(())
}

fn local_moment(day: Date, time_text: &str, now: &ZonedDateTime) -> Result<i64> {
    let Ok(time) = Time::strptime("%H:%M", time_text) else {
        bail!("{time_text} isn't a time like 15:30.");
    };
    Ok(day
        .to_datetime(time)
        .to_zoned_datetime(now.time_zone().clone())?
        .timestamp()
        .as_second())
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::database;

    fn thursday_morning() -> ZonedDateTime {
        "2026-12-03T10:15:00[Europe/Rome]".parse().unwrap()
    }

    fn seconds(text: &str) -> i64 {
        text.parse::<ZonedDateTime>().unwrap().timestamp().as_second()
    }

    fn new_database() -> Connection {
        let mut connection = Connection::open_in_memory().unwrap();
        database::bring_schema_up_to_date(&mut connection).unwrap();
        connection
    }

    fn add(connection: &Connection, title: &str, day: &str, starts: &str) -> String {
        let new_event = NewEvent {
            title: title.to_owned(),
            day: day.to_owned(),
            starts: starts.to_owned(),
            from_message_id: None,
        };
        add_event(connection, &new_event, &thursday_morning()).unwrap()
    }

    #[test]
    fn saving_an_event_moves_it_and_keeps_all_day_days() {
        let connection = new_database();
        let call = add(&connection, "Call with Kiko", "2026-12-03", "15:00");
        let detail = read_event_detail(&connection, &call, &thursday_morning())
            .unwrap()
            .unwrap();
        save_event(
            &connection,
            &call,
            &EventChanges {
                calendar_id: detail.calendar_id.clone(),
                title: "Call with Kiko, phase 2".to_owned(),
                day: "2026-12-04".to_owned(),
                starts: "23:30".to_owned(),
                ends: "00:15".to_owned(),
                is_all_day: false,
                location: "Google Meet".to_owned(),
                notes: String::new(),
                alert_minutes_before: Some(10),
            },
            &thursday_morning(),
        )
        .unwrap();
        let (starts_at, ends_at): (i64, i64) = connection
            .query_row(
                "SELECT starts_at, ends_at FROM events WHERE id = ?1",
                params![call],
                |row| Ok((row.get(0)?, row.get(1)?)),
            )
            .unwrap();
        assert_eq!(starts_at, seconds("2026-12-04T23:30:00[Europe/Rome]"));
        assert_eq!(ends_at, seconds("2026-12-05T00:15:00[Europe/Rome]"));
        let detail = read_event_detail(&connection, &call, &thursday_morning())
            .unwrap()
            .unwrap();
        assert_eq!(detail.day_label, "Tomorrow");
        assert_eq!(detail.alert_minutes_before, Some(10));
    }

    #[test]
    fn block_time_puts_the_todo_in_the_calendar_at_the_next_hour() {
        let connection = new_database();
        connection
            .execute(
                "INSERT INTO todos (id, title, due_on, created_at) VALUES ('t1', 'Estimate the B2B area', '2026-12-03', 0)",
                [],
            )
            .unwrap();
        let event_id = block_time_for_todo(&connection, "t1", &thursday_morning()).unwrap();
        let detail = read_event_detail(&connection, &event_id, &thursday_morning())
            .unwrap()
            .unwrap();
        assert_eq!((detail.starts.as_str(), detail.ends.as_str()), ("11:00", "12:00"));
        assert_eq!(detail.todo.unwrap().title, "Estimate the B2B area");
    }
}
