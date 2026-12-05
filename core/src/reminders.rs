use anyhow::Result;
use jiff::ZonedDateTime;
use rusqlite::{Connection, params};
use serde::Serialize;
use ts_rs::TS;
use ulid::Ulid;

use crate::time_labels::{day_label, local_time};

#[derive(Debug, Clone, PartialEq, Serialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct ReminderRow {
    pub reminder_id: String,
    pub title: String,
    #[ts(type = "number")]
    pub remind_at: i64,
    /// "Today 11:30", "Sat 10:00"
    pub time_label: String,
    /// The conversation it reminds about, if it was set on an email.
    pub conversation_id: Option<String>,
    pub is_due: bool,
}

pub fn read_open_reminders(connection: &Connection, now: &ZonedDateTime) -> Result<Vec<ReminderRow>> {
    let mut statement = connection.prepare(
        "SELECT reminders.id, reminders.title, reminders.remind_at, messages.conversation_id
         FROM reminders LEFT JOIN messages ON messages.id = reminders.from_message_id
         WHERE reminders.done_at IS NULL ORDER BY reminders.remind_at",
    )?;
    let reminders = statement
        .query_map([], |row| {
            let remind_at: i64 = row.get(2)?;
            let moment = local_time(remind_at, now);
            Ok(ReminderRow {
                reminder_id: row.get(0)?,
                title: row.get(1)?,
                remind_at,
                time_label: format!("{} {}", day_label(moment.date(), now.date()), moment.strftime("%H:%M")),
                conversation_id: row.get(3)?,
                is_due: remind_at <= now.timestamp().as_second(),
            })
        })?
        .collect::<rusqlite::Result<Vec<_>>>()?;
    Ok(reminders)
}

pub fn add_reminder(
    connection: &Connection,
    title: &str,
    remind_at: i64,
    from_message_id: Option<&str>,
) -> Result<String> {
    let reminder_id = Ulid::generate().to_string();
    connection.execute(
        "INSERT INTO reminders (id, title, remind_at, from_message_id, created_at)
         VALUES (?1, ?2, ?3, ?4, unixepoch())",
        params![reminder_id, title.trim(), remind_at, from_message_id],
    )?;
    Ok(reminder_id)
}

/// Replying ticks off the open to-dos and reminders made from the conversation the reply is in.
/// The to-dos of a note's lines stay: the note's lines say when they are done.
pub fn tick_off_plans_for_reply(connection: &Connection, reply_message_id: &str, now: &ZonedDateTime) -> Result<()> {
    for (table, which) in [("todos", "note_id IS NULL"), ("reminders", "1")] {
        connection.execute(
            &format!(
                "UPDATE {table} SET done_at = ?2
                 WHERE done_at IS NULL AND {which} AND from_message_id IN (
                     SELECT id FROM messages WHERE conversation_id =
                         (SELECT conversation_id FROM messages WHERE id = ?1))"
            ),
            params![reply_message_id, now.timestamp().as_second()],
        )?;
    }
    Ok(())
}
