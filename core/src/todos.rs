use anyhow::Result;
use jiff::civil::{Date, Time};
use jiff::{ToSpan, ZonedDateTime};
use rusqlite::{Connection, OptionalExtension, params};
use serde::{Deserialize, Serialize};
use ts_rs::TS;
use ulid::Ulid;

use crate::time_labels::{day_label, days_between, local_time, short_time_label};

/// The colours lists and calendars can have, in the order new ones get them.
pub const COLOURS: [&str; 6] = ["#2f6bff", "#16a34a", "#e08a00", "#8e4ec6", "#e5484d", "#0c8599"];

/// The grey of to-dos without a list.
const NO_LIST_COLOUR: &str = "#9aa0aa";

#[derive(Debug, Clone, PartialEq, Serialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct TodoScreen {
    pub lists: Vec<TodoList>,
    pub open_count: u32,
    /// Open to-dos by when they are due: Overdue, Today, Tomorrow, This week, Later, No date.
    pub groups: Vec<TodoGroup>,
    pub done: Vec<TodoRow>,
    pub day_choices: Vec<DayChoice>,
    pub colours: Vec<String>,
}

#[derive(Debug, Clone, PartialEq, Serialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct TodoList {
    pub list_id: String,
    pub name: String,
    pub colour: String,
    pub open_count: u32,
}

#[derive(Debug, Clone, PartialEq, Serialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct TodoGroup {
    pub title: String,
    pub is_overdue: bool,
    pub rows: Vec<TodoRow>,
}

#[derive(Debug, Clone, PartialEq, Serialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct TodoRow {
    pub todo_id: String,
    pub title: String,
    pub due_label: String,
    pub is_overdue: bool,
    pub is_due_today: bool,
    pub remind_label: String,
    /// "1/3" when it has steps.
    pub steps_label: String,
    pub has_notes: bool,
    /// Who sent the email it was made from.
    pub from_sender: String,
    pub list_name: String,
    pub colour: String,
    pub is_done: bool,
    /// The note whose line it is.
    pub note: Option<NoteLink>,
    /// The item it was imported from.
    pub imported: Option<ImportedLink>,
}

#[derive(Debug, Clone, PartialEq, Serialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct NoteLink {
    pub note_id: String,
    pub title: String,
}

#[derive(Debug, Clone, PartialEq, Serialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct ImportedLink {
    /// "GitHub"
    pub service_name: String,
    /// "kiko-shop#231"
    pub label: String,
    /// Where it opens in its own app.
    pub address: String,
}

/// The note and imported item of a to-do: `origin_of` reads these columns.
const ORIGIN_COLUMNS: &str = "notes.id, notes.title, connections.service, todos.imported_label, todos.imported_address";
const ORIGIN_JOINS: &str = "LEFT JOIN notes ON notes.id = todos.note_id
         LEFT JOIN connections ON connections.id = todos.connection_id";

/// The note and imported item from the `ORIGIN_COLUMNS` of `row`, the first at `first`.
fn origin_of(row: &rusqlite::Row, first: usize) -> rusqlite::Result<(Option<NoteLink>, Option<ImportedLink>)> {
    let note_id: Option<String> = row.get(first)?;
    let service: Option<String> = row.get(first + 2)?;
    let note = match note_id {
        Some(note_id) => Some(NoteLink {
            note_id,
            title: row.get(first + 1)?,
        }),
        None => None,
    };
    let imported = match service {
        Some(service) => Some(ImportedLink {
            service_name: crate::connections::service(&service)
                .map_or(service.clone(), |service| service.name.to_owned()),
            label: row.get::<_, Option<String>>(first + 3)?.unwrap_or_default(),
            address: row.get::<_, Option<String>>(first + 4)?.unwrap_or_default(),
        }),
        None => None,
    };
    Ok((note, imported))
}

#[derive(Debug, Clone, PartialEq, Serialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct DayChoice {
    pub name: String,
    /// "Thu"
    pub detail: String,
    /// 2026-12-03
    pub day: String,
}

#[derive(Debug, Clone, PartialEq, Serialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct TodoDetail {
    pub todo_id: String,
    pub title: String,
    pub notes: String,
    pub due_on: Option<String>,
    pub due_label: String,
    pub is_overdue: bool,
    #[ts(type = "number | null")]
    pub remind_at: Option<i64>,
    pub remind_label: String,
    pub remind_choices: Vec<TimeChoice>,
    pub list_id: Option<String>,
    pub list_name: String,
    pub colour: String,
    pub steps: Vec<TodoStep>,
    pub steps_done: u32,
    pub source_email: Option<SourceEmail>,
    /// The event made with Block time.
    pub blocked_time: Option<LinkedEvent>,
    pub is_done: bool,
    pub created_label: String,
    pub note: Option<NoteLink>,
    pub imported: Option<ImportedLink>,
}

#[derive(Debug, Clone, PartialEq, Serialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct TimeChoice {
    pub name: String,
    /// "09:00"
    pub detail: String,
    #[ts(type = "number")]
    pub at: i64,
}

#[derive(Debug, Clone, PartialEq, Serialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct TodoStep {
    pub step_id: String,
    pub title: String,
    pub is_done: bool,
}

/// The email a to-do, event or reminder was made from.
#[derive(Debug, Clone, PartialEq, Serialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct SourceEmail {
    pub conversation_id: String,
    pub message_id: String,
    pub sender_name: String,
    pub subject: String,
    pub time_label: String,
    pub preview: String,
}

#[derive(Debug, Clone, PartialEq, Serialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct LinkedEvent {
    pub event_id: String,
    /// "Fri 10:00"
    pub label: String,
    pub colour: String,
}

#[derive(Debug, Clone, PartialEq, Deserialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct TodoChanges {
    pub title: String,
    pub notes: String,
    pub due_on: Option<String>,
    #[ts(type = "number | null")]
    pub remind_at: Option<i64>,
    pub list_id: Option<String>,
}

/// What a typed to-do means, shown while typing: "Call Anna tomorrow #work".
#[derive(Debug, Clone, PartialEq, Serialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct TypedTodo {
    pub title: String,
    pub due_on: Option<String>,
    pub due_label: String,
    pub list_name: String,
    pub list_is_new: bool,
}

#[derive(Debug, Clone, PartialEq, Deserialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct NewTodo {
    pub typed: String,
    /// The list shown when it was typed, unless the typed words name one.
    pub list_id: Option<String>,
    pub from_message_id: Option<String>,
    pub due_on: Option<String>,
}

pub fn read_todo_screen(connection: &Connection, list_id: Option<&str>, now: &ZonedDateTime) -> Result<TodoScreen> {
    let today = now.date();
    let rows = read_rows(connection, list_id, now)?;
    let (done, open): (Vec<_>, Vec<_>) = rows.into_iter().partition(|row| row.0.is_done);
    let open_count = open.len() as u32;

    let sunday = today
        .checked_add((6 - today.weekday().to_monday_zero_offset() as i64).days())
        .unwrap_or(today);
    let group_of = |due_on: Option<Date>| match due_on {
        None => "No date",
        Some(day) if day < today => "Overdue",
        Some(day) if day == today => "Today",
        Some(day) if days_between(today, day) == 1 => "Tomorrow",
        Some(day) if day <= sunday => "This week",
        Some(_) => "Later",
    };
    let mut groups: Vec<TodoGroup> = ["Overdue", "Today", "Tomorrow", "This week", "Later", "No date"]
        .into_iter()
        .map(|title| TodoGroup {
            title: title.to_owned(),
            is_overdue: title == "Overdue",
            rows: Vec::new(),
        })
        .collect();
    for (row, due_on) in open {
        let title = group_of(due_on);
        if let Some(group) = groups.iter_mut().find(|group| group.title == title) {
            group.rows.push(row);
        }
    }
    groups.retain(|group| !group.rows.is_empty());

    Ok(TodoScreen {
        lists: read_lists(connection)?,
        open_count,
        groups,
        done: done.into_iter().map(|(row, _)| row).collect(),
        day_choices: day_choices(today),
        colours: COLOURS.iter().map(|colour| colour.to_string()).collect(),
    })
}

/// Today, Tomorrow and next Monday.
pub fn day_choices(today: Date) -> Vec<DayChoice> {
    let next_monday = today
        .checked_add((7 - today.weekday().to_monday_zero_offset() as i64).days())
        .unwrap_or(today);
    [
        ("Today", today),
        ("Tomorrow", today.tomorrow().unwrap_or(today)),
        ("Next week", next_monday),
    ]
    .into_iter()
    .map(|(name, day)| DayChoice {
        name: name.to_owned(),
        detail: day.strftime("%a").to_string(),
        day: day.to_string(),
    })
    .collect()
}

pub fn read_lists(connection: &Connection) -> Result<Vec<TodoList>> {
    let mut statement = connection.prepare(
        "SELECT id, name, colour,
                (SELECT count(*) FROM todos WHERE list_id = todo_lists.id AND done_at IS NULL AND deleted_at IS NULL)
         FROM todo_lists ORDER BY created_at",
    )?;
    let lists = statement
        .query_map([], |row| {
            Ok(TodoList {
                list_id: row.get(0)?,
                name: row.get(1)?,
                colour: row.get(2)?,
                open_count: row.get(3)?,
            })
        })?
        .collect::<rusqlite::Result<Vec<_>>>()?;
    Ok(lists)
}

/// Every to-do of the list (or of all lists), with its due day.
fn read_rows(
    connection: &Connection,
    list_id: Option<&str>,
    now: &ZonedDateTime,
) -> Result<Vec<(TodoRow, Option<Date>)>> {
    let today = now.date();
    let mut statement = connection.prepare(&format!(
        "SELECT todos.id, todos.title, todos.due_on, todos.remind_at, todos.notes != '',
                (SELECT count(*) FROM todo_steps WHERE todo_id = todos.id AND is_done),
                (SELECT count(*) FROM todo_steps WHERE todo_id = todos.id),
                coalesce(messages.sender_name, ''), coalesce(todo_lists.name, ''), todo_lists.colour,
                todos.done_at IS NOT NULL, {ORIGIN_COLUMNS}
         FROM todos
         LEFT JOIN todo_lists ON todo_lists.id = todos.list_id
         LEFT JOIN messages ON messages.id = todos.from_message_id
         {ORIGIN_JOINS}
         WHERE todos.deleted_at IS NULL AND (?1 IS NULL OR todos.list_id = ?1)
         ORDER BY todos.done_at IS NOT NULL, coalesce(todos.due_on, '9999'), todos.done_at DESC, todos.created_at"
    ))?;
    let rows = statement
        .query_map(params![list_id], |row| {
            let due_on: Option<String> = row.get(2)?;
            let due_on: Option<Date> = due_on.and_then(|day| day.parse().ok());
            let remind_at: Option<i64> = row.get(3)?;
            let steps_done: u32 = row.get(5)?;
            let steps: u32 = row.get(6)?;
            let colour: Option<String> = row.get(9)?;
            let is_done: bool = row.get(10)?;
            let (note, imported) = origin_of(row, 11)?;
            Ok((
                TodoRow {
                    todo_id: row.get(0)?,
                    title: row.get(1)?,
                    due_label: due_on.map(|day| day_label(day, today)).unwrap_or_default(),
                    is_overdue: !is_done && due_on.is_some_and(|day| day < today),
                    is_due_today: due_on == Some(today),
                    remind_label: remind_at.map(|at| remind_label(at, due_on, now)).unwrap_or_default(),
                    steps_label: if steps > 0 {
                        format!("{steps_done}/{steps}")
                    } else {
                        String::new()
                    },
                    has_notes: row.get(4)?,
                    from_sender: row.get(7)?,
                    list_name: row.get(8)?,
                    colour: colour.unwrap_or_else(|| NO_LIST_COLOUR.to_owned()),
                    is_done,
                    note,
                    imported,
                },
                due_on,
            ))
        })?
        .collect::<rusqlite::Result<Vec<_>>>()?;
    Ok(rows)
}

/// "11:30" on the day it's due, "Fri 09:00" otherwise.
fn remind_label(remind_at: i64, due_on: Option<Date>, now: &ZonedDateTime) -> String {
    let today = now.date();
    let moment = local_time(remind_at, now);
    if Some(moment.date()) == due_on || (due_on.is_none() && moment.date() == today) {
        moment.strftime("%H:%M").to_string()
    } else {
        format!("{} {}", day_label(moment.date(), today), moment.strftime("%H:%M"))
    }
}

pub fn read_todo_detail(connection: &Connection, todo_id: &str, now: &ZonedDateTime) -> Result<Option<TodoDetail>> {
    let today = now.date();
    let todo = connection
        .query_row(
            &format!(
                "SELECT todos.title, todos.notes, todos.due_on, todos.remind_at, todos.list_id,
                        coalesce(todo_lists.name, ''), todo_lists.colour, todos.from_message_id,
                        todos.done_at IS NOT NULL, todos.created_at, {ORIGIN_COLUMNS}
                 FROM todos LEFT JOIN todo_lists ON todo_lists.id = todos.list_id
                 {ORIGIN_JOINS}
                 WHERE todos.id = ?1 AND todos.deleted_at IS NULL"
            ),
            params![todo_id],
            |row| {
                let due_on: Option<String> = row.get(2)?;
                let remind_at: Option<i64> = row.get(3)?;
                let colour: Option<String> = row.get(6)?;
                let from_message_id: Option<String> = row.get(7)?;
                let created_at: i64 = row.get(9)?;
                let (note, imported) = origin_of(row, 10)?;
                let made_from = match (&note, &imported, &from_message_id) {
                    (Some(_), _, _) => "Made from a note".to_owned(),
                    (_, Some(imported), _) => format!("Imported from {}", imported.service_name),
                    (_, _, Some(_)) => "Made from an email".to_owned(),
                    _ => "Added".to_owned(),
                };
                Ok((
                    TodoDetail {
                        todo_id: todo_id.to_owned(),
                        title: row.get(0)?,
                        notes: row.get(1)?,
                        due_label: String::new(),
                        is_overdue: false,
                        remind_label: String::new(),
                        remind_choices: Vec::new(),
                        due_on,
                        remind_at,
                        list_id: row.get(4)?,
                        list_name: row.get(5)?,
                        colour: colour.unwrap_or_else(|| NO_LIST_COLOUR.to_owned()),
                        steps: Vec::new(),
                        steps_done: 0,
                        source_email: None,
                        blocked_time: None,
                        is_done: row.get(8)?,
                        created_label: if made_from == "Added" {
                            format!("Added {}", short_time_label(created_at, now))
                        } else {
                            format!("{made_from}, {}", short_time_label(created_at, now))
                        },
                        note,
                        imported,
                    },
                    from_message_id,
                ))
            },
        )
        .optional()?;
    let Some((mut detail, from_message_id)) = todo else {
        return Ok(None);
    };

    let due_on: Option<Date> = detail.due_on.as_deref().and_then(|day| day.parse().ok());
    detail.due_label = due_on.map(|day| day_label(day, today)).unwrap_or_default();
    detail.is_overdue = !detail.is_done && due_on.is_some_and(|day| day < today);
    detail.remind_label = detail
        .remind_at
        .map(|at| remind_label(at, due_on, now))
        .unwrap_or_default();
    detail.remind_choices = remind_choices(due_on.unwrap_or(today), now);

    let mut statement =
        connection.prepare("SELECT id, title, is_done FROM todo_steps WHERE todo_id = ?1 ORDER BY position")?;
    detail.steps = statement
        .query_map(params![todo_id], |row| {
            Ok(TodoStep {
                step_id: row.get(0)?,
                title: row.get(1)?,
                is_done: row.get(2)?,
            })
        })?
        .collect::<rusqlite::Result<Vec<_>>>()?;
    detail.steps_done = detail.steps.iter().filter(|step| step.is_done).count() as u32;
    if let Some(message_id) = from_message_id {
        detail.source_email = read_source_email(connection, &message_id, now)?;
    }
    detail.blocked_time = connection
        .query_row(
            "SELECT events.id, events.starts_at, calendars.colour FROM events
             JOIN calendars ON calendars.id = events.calendar_id
             WHERE events.todo_id = ?1 AND events.deleted_at IS NULL ORDER BY events.starts_at LIMIT 1",
            params![todo_id],
            |row| {
                let starts_at: i64 = row.get(1)?;
                let start = local_time(starts_at, now);
                Ok(LinkedEvent {
                    event_id: row.get(0)?,
                    label: format!("{} {}", day_label(start.date(), today), start.strftime("%H:%M")),
                    colour: row.get(2)?,
                })
            },
        )
        .optional()?;
    Ok(Some(detail))
}

/// Morning, afternoon and evening of `day`.
fn remind_choices(day: Date, now: &ZonedDateTime) -> Vec<TimeChoice> {
    [("Morning", 9), ("Afternoon", 13), ("Evening", 18)]
        .into_iter()
        .filter_map(|(name, hour)| {
            let at = day
                .to_datetime(Time::new(hour, 0, 0, 0).ok()?)
                .to_zoned_datetime(now.time_zone().clone())
                .ok()?;
            Some(TimeChoice {
                name: name.to_owned(),
                detail: at.strftime("%H:%M").to_string(),
                at: at.timestamp().as_second(),
            })
        })
        .collect()
}

pub fn read_source_email(
    connection: &Connection,
    message_id: &str,
    now: &ZonedDateTime,
) -> Result<Option<SourceEmail>> {
    let source_email = connection
        .query_row(
            "SELECT conversation_id, sender_name, subject, received_at, preview FROM messages WHERE id = ?1",
            params![message_id],
            |row| {
                Ok(SourceEmail {
                    conversation_id: row.get(0)?,
                    message_id: message_id.to_owned(),
                    sender_name: row.get(1)?,
                    subject: row.get(2)?,
                    time_label: short_time_label(row.get(3)?, now),
                    preview: row.get(4)?,
                })
            },
        )
        .optional()?;
    Ok(source_email)
}

/// Adds the typed to-do; a list the words name that doesn't exist yet is made.
pub fn add_todo(connection: &Connection, new_todo: &NewTodo, now: &ZonedDateTime) -> Result<String> {
    let typed = read_typed_todo(connection, &new_todo.typed, now)?;
    let list_id = if typed.list_name.is_empty() {
        new_todo.list_id.clone()
    } else if typed.list_is_new {
        Some(add_list(connection, &typed.list_name, None)?)
    } else {
        list_named(connection, &typed.list_name)?
    };
    let todo_id = Ulid::generate().to_string();
    connection.execute(
        "INSERT INTO todos (id, title, due_on, list_id, from_message_id, created_at)
         VALUES (?1, ?2, ?3, ?4, ?5, ?6)",
        params![
            todo_id,
            typed.title,
            typed.due_on.or(new_todo.due_on.clone()),
            list_id,
            new_todo.from_message_id,
            now.timestamp().as_second()
        ],
    )?;
    Ok(todo_id)
}

/// Finds a day ("today", "tomorrow", "fri", "next week") and a "#list" in the words.
pub fn read_typed_todo(connection: &Connection, typed: &str, now: &ZonedDateTime) -> Result<TypedTodo> {
    let today = now.date();
    let mut words: Vec<&str> = typed.split_whitespace().collect();
    let mut due_on = None;

    if let Some(position) = words
        .windows(2)
        .position(|pair| pair[0].eq_ignore_ascii_case("next") && pair[1].eq_ignore_ascii_case("week"))
    {
        due_on = day_choices(today)
            .last()
            .and_then(|monday| monday.day.parse::<Date>().ok());
        words.drain(position..position + 2);
    } else if let Some(position) = words.iter().position(|word| day_named(word, today).is_some()) {
        due_on = day_named(words[position], today);
        words.remove(position);
    }

    let mut list_name = String::new();
    let mut list_is_new = false;
    if let Some(position) = words.iter().position(|word| word.len() > 1 && word.starts_with('#')) {
        let typed_name = &words[position][1..];
        let existing = read_lists(connection)?
            .into_iter()
            .find(|list| list.name.to_lowercase().starts_with(&typed_name.to_lowercase()));
        list_name = match existing {
            Some(list) => list.name,
            None => {
                list_is_new = true;
                let mut characters = typed_name.chars();
                characters
                    .next()
                    .map(|first| first.to_uppercase().chain(characters).collect())
                    .unwrap_or_default()
            }
        };
        words.remove(position);
    }

    Ok(TypedTodo {
        title: words.join(" "),
        due_label: due_on.map(|day| day_label(day, today)).unwrap_or_default(),
        due_on: due_on.map(|day| day.to_string()),
        list_name,
        list_is_new,
    })
}

fn day_named(word: &str, today: Date) -> Option<Date> {
    let word = word.to_lowercase();
    if word == "today" {
        return Some(today);
    }
    if word == "tomorrow" {
        return today.tomorrow().ok();
    }
    let weekday = ["mon", "tue", "wed", "thu", "fri", "sat", "sun"]
        .iter()
        .position(|short| word.len() >= 3 && (word.starts_with(short) && day_name_matches(&word)))?;
    let days_ahead = (weekday as i64 - today.weekday().to_monday_zero_offset() as i64 + 6).rem_euclid(7) + 1;
    today.checked_add(days_ahead.days()).ok()
}

fn day_name_matches(word: &str) -> bool {
    [
        "monday",
        "tuesday",
        "wednesday",
        "thursday",
        "friday",
        "saturday",
        "sunday",
    ]
    .iter()
    .any(|day| day.starts_with(word))
}

fn list_named(connection: &Connection, name: &str) -> Result<Option<String>> {
    Ok(connection
        .query_row("SELECT id FROM todo_lists WHERE name = ?1", params![name], |row| {
            row.get(0)
        })
        .optional()?)
}

/// A reminder: a to-do with a time, due on that time's day.
pub fn add_todo_with_time(
    connection: &Connection,
    title: &str,
    remind_at: i64,
    from_message_id: Option<&str>,
    now: &ZonedDateTime,
) -> Result<String> {
    let todo_id = Ulid::generate().to_string();
    connection.execute(
        "INSERT INTO todos (id, title, due_on, remind_at, from_message_id, created_at)
         VALUES (?1, ?2, ?3, ?4, ?5, ?6)",
        params![
            todo_id,
            title.trim(),
            local_time(remind_at, now).date().to_string(),
            remind_at,
            from_message_id,
            now.timestamp().as_second()
        ],
    )?;
    Ok(todo_id)
}

/// Replying ticks off the open to-dos made from the conversation the reply is in.
/// The to-dos of a note's lines stay: the note's lines say when they are done.
pub fn tick_off_todos_for_reply(connection: &Connection, reply_message_id: &str, now: &ZonedDateTime) -> Result<()> {
    connection.execute(
        "UPDATE todos SET done_at = ?2
         WHERE done_at IS NULL AND note_id IS NULL AND from_message_id IN (
             SELECT id FROM messages WHERE conversation_id =
                 (SELECT conversation_id FROM messages WHERE id = ?1))",
        params![reply_message_id, now.timestamp().as_second()],
    )?;
    Ok(())
}

pub fn save_todo(connection: &Connection, todo_id: &str, changes: &TodoChanges) -> Result<()> {
    connection.execute(
        "UPDATE todos SET title = ?2, notes = ?3, due_on = ?4, remind_at = ?5, list_id = ?6 WHERE id = ?1",
        params![
            todo_id,
            changes.title.trim(),
            changes.notes,
            changes.due_on,
            changes.remind_at,
            changes.list_id
        ],
    )?;
    Ok(())
}

pub fn add_step(connection: &Connection, todo_id: &str, title: &str) -> Result<()> {
    connection.execute(
        "INSERT INTO todo_steps (id, todo_id, title, position)
         VALUES (?1, ?2, ?3, (SELECT coalesce(max(position), 0) + 1 FROM todo_steps WHERE todo_id = ?2))",
        params![Ulid::generate().to_string(), todo_id, title.trim()],
    )?;
    Ok(())
}

pub fn set_step_done(connection: &Connection, step_id: &str, is_done: bool) -> Result<()> {
    connection.execute(
        "UPDATE todo_steps SET is_done = ?2 WHERE id = ?1",
        params![step_id, is_done],
    )?;
    Ok(())
}

pub fn remove_step(connection: &Connection, step_id: &str) -> Result<()> {
    connection.execute("DELETE FROM todo_steps WHERE id = ?1", params![step_id])?;
    Ok(())
}

/// The first colour no list (or calendar) has yet; once all are taken, they go round again.
pub fn unused_colour(connection: &Connection, table: &str) -> Result<String> {
    let mut statement = connection.prepare(&format!("SELECT lower(colour) FROM {table}"))?;
    let used = statement
        .query_map([], |row| row.get(0))?
        .collect::<rusqlite::Result<Vec<String>>>()?;
    let unused = COLOURS
        .iter()
        .find(|colour| !used.iter().any(|used| used.starts_with(*colour)));
    Ok(unused.unwrap_or(&COLOURS[used.len() % COLOURS.len()]).to_string())
}

/// A list with the next unused colour unless one is chosen. Returns its id.
pub fn add_list(connection: &Connection, name: &str, colour: Option<&str>) -> Result<String> {
    let colour = match colour {
        Some(colour) => colour.to_owned(),
        None => unused_colour(connection, "todo_lists")?,
    };
    let list_id = Ulid::generate().to_string();
    connection.execute(
        "INSERT INTO todo_lists (id, name, colour, created_at) VALUES (?1, ?2, ?3, unixepoch())",
        params![list_id, name.trim(), colour],
    )?;
    Ok(list_id)
}

/// Its to-dos stay, without a list.
pub fn remove_list(connection: &Connection, list_id: &str) -> Result<()> {
    connection.execute("DELETE FROM todo_lists WHERE id = ?1", params![list_id])?;
    Ok(())
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::database;

    fn thursday_morning() -> ZonedDateTime {
        "2026-12-03T10:15:00[Europe/Rome]".parse().unwrap()
    }

    fn new_database() -> Connection {
        let mut connection = Connection::open_in_memory().unwrap();
        database::bring_schema_up_to_date(&mut connection).unwrap();
        connection
    }

    fn add(connection: &Connection, typed: &str) -> String {
        let new_todo = NewTodo {
            typed: typed.to_owned(),
            list_id: None,
            from_message_id: None,
            due_on: None,
        };
        add_todo(connection, &new_todo, &thursday_morning()).unwrap()
    }

    #[test]
    fn typed_days_and_lists_are_taken_out_of_the_title() {
        let connection = new_database();
        add_list(&connection, "Work", None).unwrap();
        let typed = |words: &str| read_typed_todo(&connection, words, &thursday_morning()).unwrap();

        let call = typed("Call Anna tomorrow #wo");
        assert_eq!(call.title, "Call Anna");
        assert_eq!(call.due_on.as_deref(), Some("2026-12-04"));
        assert_eq!(call.list_name, "Work");
        assert!(!call.list_is_new);

        let rope = typed("Buy a rope saturday #climbing");
        assert_eq!(rope.title, "Buy a rope");
        assert_eq!(rope.due_label, "Sat");
        assert_eq!(rope.list_name, "Climbing");
        assert!(rope.list_is_new);

        assert_eq!(typed("Plan the trip next week").due_on.as_deref(), Some("2026-12-07"));
        assert_eq!(typed("Thursday notes").due_on.as_deref(), Some("2026-12-10"));
        assert_eq!(typed("Read the manual").due_on, None);
    }

    #[test]
    fn open_todos_are_grouped_by_when_they_are_due() {
        let connection = new_database();
        add(&connection, "Renew the domain today");
        add(&connection, "Send the invoices tomorrow");
        add(&connection, "Book the hotel");
        let estimate = add(&connection, "Estimate the B2B area next week");
        connection
            .execute(
                "UPDATE todos SET due_on = '2026-12-01' WHERE title = 'Book the hotel'",
                [],
            )
            .unwrap();
        connection
            .execute("UPDATE todos SET done_at = 1 WHERE id = ?1", params![estimate])
            .unwrap();

        let screen = read_todo_screen(&connection, None, &thursday_morning()).unwrap();
        let groups: Vec<(&str, Vec<&str>)> = screen
            .groups
            .iter()
            .map(|group| {
                (
                    group.title.as_str(),
                    group.rows.iter().map(|row| row.title.as_str()).collect(),
                )
            })
            .collect();
        assert_eq!(
            groups,
            [
                ("Overdue", vec!["Book the hotel"]),
                ("Today", vec!["Renew the domain"]),
                ("Tomorrow", vec!["Send the invoices"]),
            ]
        );
        assert_eq!(screen.open_count, 3);
        assert_eq!(screen.done[0].title, "Estimate the B2B area");
    }

    #[test]
    fn a_todo_shows_its_steps_list_and_reminder() {
        let connection = new_database();
        let todo_id = add(&connection, "Send the invoices tomorrow #studio");
        add_step(&connection, &todo_id, "Download the Hetzner invoice").unwrap();
        add_step(&connection, &todo_id, "Zip and send").unwrap();
        let detail = read_todo_detail(&connection, &todo_id, &thursday_morning())
            .unwrap()
            .unwrap();
        set_step_done(&connection, &detail.steps[0].step_id, true).unwrap();
        let morning = detail.remind_choices[0].at;
        save_todo(
            &connection,
            &todo_id,
            &TodoChanges {
                title: "Send the November invoices".to_owned(),
                notes: "Figma is missing".to_owned(),
                due_on: detail.due_on.clone(),
                remind_at: Some(morning),
                list_id: detail.list_id.clone(),
            },
        )
        .unwrap();

        let detail = read_todo_detail(&connection, &todo_id, &thursday_morning())
            .unwrap()
            .unwrap();
        assert_eq!(detail.title, "Send the November invoices");
        assert_eq!(detail.list_name, "Studio");
        assert_eq!(detail.due_label, "Tomorrow");
        assert_eq!(detail.remind_label, "09:00");
        assert_eq!(detail.steps_done, 1);
        let row = &read_todo_screen(&connection, None, &thursday_morning()).unwrap().groups[0].rows[0];
        assert_eq!(row.steps_label, "1/2");
        assert!(row.has_notes);
    }
}
