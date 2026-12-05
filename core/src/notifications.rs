//! System notifications for reminders, to-do reminders and event alerts.
//! Each is shown once; one that is a day late (an event: an hour after it
//! started) is not shown any more.

use anyhow::Result;
use jiff::ZonedDateTime;
use rusqlite::{Connection, params};
use serde::Serialize;
use ts_rs::TS;

use crate::calendar::read_occurrences;
use crate::time_labels::local_time;

/// Event alerts are looked for this far ahead.
const LONGEST_ALERT: i64 = 7 * 86_400;

#[derive(Debug, Clone, PartialEq, Serialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct DueNotification {
    pub notification_id: String,
    pub title: String,
    pub body: String,
    /// What pressing it opens: "conversation:<id>", "todo:<id>" or "event:<id>".
    pub opens: String,
}

struct Candidate {
    notification_id: String,
    due_at: i64,
    notification: DueNotification,
}

/// The notifications to show now; they count as shown from here on.
pub fn take_due_notifications(connection: &Connection, now: &ZonedDateTime) -> Result<Vec<DueNotification>> {
    let now_seconds = now.timestamp().as_second();
    let mut due = Vec::new();
    for candidate in candidates(connection, now)? {
        if candidate.due_at > now_seconds {
            continue;
        }
        let is_new = connection.execute(
            "INSERT OR IGNORE INTO shown_notifications (notification_id, shown_at) VALUES (?1, ?2)",
            params![candidate.notification_id, now_seconds],
        )? == 1;
        if is_new {
            due.push(candidate.notification);
        }
    }
    Ok(due)
}

/// When the next notification is due, to wake up for it.
pub fn next_notification_at(connection: &Connection, now: &ZonedDateTime) -> Result<Option<i64>> {
    let now_seconds = now.timestamp().as_second();
    Ok(candidates(connection, now)?
        .into_iter()
        .map(|candidate| candidate.due_at)
        .filter(|due_at| *due_at > now_seconds)
        .min())
}

fn candidates(connection: &Connection, now: &ZonedDateTime) -> Result<Vec<Candidate>> {
    let now_seconds = now.timestamp().as_second();
    let mut candidates = Vec::new();

    let mut statement = connection.prepare(
        "SELECT 'reminder', reminders.id, reminders.title, reminders.remind_at,
                coalesce('conversation:' || messages.conversation_id, 'reminder:' || reminders.id)
         FROM reminders LEFT JOIN messages ON messages.id = reminders.from_message_id
         WHERE reminders.done_at IS NULL AND reminders.remind_at > ?1
         UNION ALL
         SELECT 'todo', id, title, remind_at, 'todo:' || id FROM todos
         WHERE remind_at > ?1 AND done_at IS NULL AND deleted_at IS NULL",
    )?;
    let rows = statement.query_map(params![now_seconds - 86_400], |row| {
        let kind: String = row.get(0)?;
        let id: String = row.get(1)?;
        let remind_at: i64 = row.get(3)?;
        Ok(Candidate {
            notification_id: format!("{kind}:{id}:{remind_at}"),
            due_at: remind_at,
            notification: DueNotification {
                notification_id: format!("{kind}:{id}"),
                title: row.get(2)?,
                body: if kind == "todo" { "To-do" } else { "Reminder" }.to_owned(),
                opens: row.get(4)?,
            },
        })
    })?;
    for row in rows {
        candidates.push(row?);
    }

    for occurrence in read_occurrences(connection, now_seconds - 3_600, now_seconds + LONGEST_ALERT, now)? {
        let Some(minutes_before) = occurrence.alert_minutes_before else {
            continue;
        };
        if occurrence.is_all_day {
            continue;
        }
        let starts = local_time(occurrence.starts_at, now).strftime("%H:%M").to_string();
        candidates.push(Candidate {
            notification_id: format!("event:{}:{}", occurrence.event_id, occurrence.starts_at),
            due_at: occurrence.starts_at - minutes_before * 60,
            notification: DueNotification {
                notification_id: format!("event:{}", occurrence.event_id),
                title: occurrence.title,
                body: if occurrence.location.is_empty() {
                    format!("Starts at {starts}")
                } else {
                    format!("Starts at {starts}, {}", occurrence.location)
                },
                opens: format!("event:{}", occurrence.event_id),
            },
        });
    }
    Ok(candidates)
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::calendar::{NewEvent, add_event};
    use crate::database;
    use crate::reminders::add_reminder;

    fn at(time: &str) -> ZonedDateTime {
        format!("2026-12-03T{time}:00[Europe/Rome]").parse().unwrap()
    }

    #[test]
    fn reminders_and_event_alerts_are_shown_once_when_due() {
        let mut connection = Connection::open_in_memory().unwrap();
        database::bring_schema_up_to_date(&mut connection).unwrap();
        add_reminder(&connection, "Call mum", at("11:30").timestamp().as_second(), None).unwrap();
        let new_event = NewEvent {
            title: "Call with Kiko".to_owned(),
            day: "2026-12-03".to_owned(),
            starts: "15:00".to_owned(),
            from_message_id: None,
        };
        let event_id = add_event(&connection, &new_event, &at("10:15")).unwrap();
        connection
            .execute(
                "UPDATE events SET alert_minutes_before = 10 WHERE id = ?1",
                params![event_id],
            )
            .unwrap();

        assert!(take_due_notifications(&connection, &at("10:15")).unwrap().is_empty());
        assert_eq!(
            next_notification_at(&connection, &at("10:15")).unwrap(),
            Some(at("11:30").timestamp().as_second())
        );
        let due = take_due_notifications(&connection, &at("11:31")).unwrap();
        assert_eq!(due[0].title, "Call mum");
        assert!(take_due_notifications(&connection, &at("11:32")).unwrap().is_empty());

        let due = take_due_notifications(&connection, &at("14:50")).unwrap();
        assert_eq!(due[0].title, "Call with Kiko");
        assert_eq!(due[0].body, "Starts at 15:00");
        assert_eq!(due[0].opens, format!("event:{event_id}"));
    }
}
