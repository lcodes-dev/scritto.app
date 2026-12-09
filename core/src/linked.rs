//! What is tied to an email: the to-dos, events and notes made from it and
//! the imported issues linked to it, for the Linked panels of a conversation
//! and a note.

use anyhow::Result;
use jiff::ZonedDateTime;
use jiff::civil::Date;
use rusqlite::{Connection, params};
use serde::Serialize;
use ts_rs::TS;

use crate::icalendar::all_day_date;
use crate::time_labels::{day_label, local_time, short_time_label};

#[derive(Debug, Clone, PartialEq, Serialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct LinkedItem {
    /// "issue", "todo", "event" or "note"
    pub kind: String,
    pub id: String,
    pub title: String,
    /// "GitHub kiko-shop#230", "Today · Reminder 11:30", "Done 11:12", "Thu 3 Dec · 15:00", or a line of the note.
    pub detail: String,
    pub is_done: bool,
    /// A reminder whose time has come.
    pub is_due: bool,
}

const FROM_THIS_CONVERSATION: &str = "IN (SELECT id FROM messages WHERE conversation_id = ?1)";

/// The issues linked to any email of the conversation, and the to-dos (open
/// first), events and notes made from one.
pub fn read_linked_to_conversation(
    connection: &Connection,
    conversation_id: &str,
    now: &ZonedDateTime,
) -> Result<Vec<LinkedItem>> {
    let mut linked = read_issues(
        connection,
        &format!("todos.from_message_id {FROM_THIS_CONVERSATION}"),
        conversation_id,
    )?;
    linked.extend(read_todos(
        connection,
        &format!(
            "todos.note_id IS NULL AND todos.connection_id IS NULL AND todos.from_message_id {FROM_THIS_CONVERSATION}"
        ),
        conversation_id,
        now,
    )?);
    linked.extend(read_events(
        connection,
        &format!("events.from_message_id {FROM_THIS_CONVERSATION}"),
        conversation_id,
        now,
    )?);
    linked.extend(read_notes(
        connection,
        &format!("notes.message_id {FROM_THIS_CONVERSATION}"),
        conversation_id,
    )?);
    Ok(linked)
}

/// The open imported issues that could be linked to the conversation: those not linked to it yet.
pub fn read_issues_to_link(connection: &Connection, conversation_id: &str) -> Result<Vec<LinkedItem>> {
    read_issues(
        connection,
        &format!(
            "todos.done_at IS NULL AND (todos.from_message_id IS NULL OR todos.from_message_id NOT {FROM_THIS_CONVERSATION})"
        ),
        conversation_id,
    )
}

pub fn read_events_of_the_notes_email(
    connection: &Connection,
    note_id: &str,
    now: &ZonedDateTime,
) -> Result<Vec<LinkedItem>> {
    read_events(
        connection,
        "(events.from_message_id = (SELECT message_id FROM notes WHERE id = ?1)
          OR events.id = (SELECT event_id FROM notes WHERE id = ?1))",
        note_id,
        now,
    )
}

fn read_todos(connection: &Connection, condition: &str, id: &str, now: &ZonedDateTime) -> Result<Vec<LinkedItem>> {
    let mut statement = connection.prepare(&format!(
        "SELECT todos.id, todos.title, todos.due_on, todos.remind_at, todos.done_at
         FROM todos WHERE todos.deleted_at IS NULL AND {condition}
         ORDER BY todos.done_at IS NOT NULL, todos.created_at"
    ))?;
    let todos = statement
        .query_map(params![id], |row| {
            let due_on: Option<String> = row.get(2)?;
            let remind_at: Option<i64> = row.get(3)?;
            let done_at: Option<i64> = row.get(4)?;
            let detail = match done_at {
                Some(done_at) => format!("Done {}", short_time_label(done_at, now)),
                None => {
                    let day = due_on.and_then(|day| day.parse::<Date>().ok());
                    let reminder = remind_at.map(|at| local_time(at, now));
                    let day = day.or(reminder.as_ref().map(|at| at.date()));
                    [
                        day.map(|day| day_label(day, now.date())),
                        reminder.map(|at| format!("Reminder {}", at.strftime("%H:%M"))),
                    ]
                    .into_iter()
                    .flatten()
                    .collect::<Vec<_>>()
                    .join(" · ")
                }
            };
            Ok(LinkedItem {
                kind: "todo".to_owned(),
                id: row.get(0)?,
                title: row.get(1)?,
                detail,
                is_done: done_at.is_some(),
                is_due: done_at.is_none() && remind_at.is_some_and(|at| at <= now.timestamp().as_second()),
            })
        })?
        .collect::<rusqlite::Result<Vec<_>>>()?;
    Ok(todos)
}

/// Imported to-dos: issues from GitHub, Jira and Linear, and tasks from Todoist.
fn read_issues(connection: &Connection, condition: &str, id: &str) -> Result<Vec<LinkedItem>> {
    let mut statement = connection.prepare(&format!(
        "SELECT todos.id, todos.title, connections.service, coalesce(todos.imported_label, ''), todos.done_at IS NOT NULL
         FROM todos JOIN connections ON connections.id = todos.connection_id
         WHERE todos.deleted_at IS NULL AND {condition}
         ORDER BY todos.done_at IS NOT NULL, connections.service, todos.created_at"
    ))?;
    let issues = statement
        .query_map(params![id], |row| {
            let service: String = row.get(2)?;
            let label: String = row.get(3)?;
            let service_name = crate::connections::service(&service).map_or(service.as_str(), |service| service.name);
            Ok(LinkedItem {
                kind: "issue".to_owned(),
                id: row.get(0)?,
                title: row.get(1)?,
                detail: if label == service_name {
                    label
                } else {
                    format!("{service_name} {label}")
                },
                is_done: row.get(4)?,
                is_due: false,
            })
        })?
        .collect::<rusqlite::Result<Vec<_>>>()?;
    Ok(issues)
}

fn read_events(connection: &Connection, condition: &str, id: &str, now: &ZonedDateTime) -> Result<Vec<LinkedItem>> {
    let mut statement = connection.prepare(&format!(
        "SELECT events.id, events.title, events.starts_at, events.is_all_day
         FROM events WHERE events.deleted_at IS NULL AND {condition}
         ORDER BY events.starts_at"
    ))?;
    let events = statement
        .query_map(params![id], |row| {
            let starts_at: i64 = row.get(2)?;
            let detail = if row.get(3)? {
                format!("{} · All day", day_label(all_day_date(starts_at), now.date()))
            } else {
                let moment = local_time(starts_at, now);
                format!(
                    "{} · {}",
                    day_label(moment.date(), now.date()),
                    moment.strftime("%H:%M")
                )
            };
            Ok(LinkedItem {
                kind: "event".to_owned(),
                id: row.get(0)?,
                title: row.get(1)?,
                detail,
                is_done: false,
                is_due: false,
            })
        })?
        .collect::<rusqlite::Result<Vec<_>>>()?;
    Ok(events)
}

fn read_notes(connection: &Connection, condition: &str, id: &str) -> Result<Vec<LinkedItem>> {
    let mut statement = connection.prepare(&format!(
        "SELECT notes.id, notes.title, notes.text FROM notes
         WHERE notes.deleted_at IS NULL AND {condition}
         ORDER BY notes.created_at"
    ))?;
    let notes = statement
        .query_map(params![id], |row| {
            let title: String = row.get(1)?;
            let text: String = row.get(2)?;
            Ok(LinkedItem {
                kind: "note".to_owned(),
                id: row.get(0)?,
                detail: first_line_after_the_title(&text, &title),
                title,
                is_done: false,
                is_due: false,
            })
        })?
        .collect::<rusqlite::Result<Vec<_>>>()?;
    Ok(notes)
}

fn first_line_after_the_title(text: &str, title: &str) -> String {
    text.lines()
        .map(str::trim)
        .filter(|line| !line.is_empty())
        .find(|line| *line != title)
        .unwrap_or_default()
        .chars()
        .take(140)
        .collect()
}
