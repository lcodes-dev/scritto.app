//! What the words typed in ⌘K would add ("call Anna tomorrow 10"), and the
//! mail, to-dos and notes they find.

use anyhow::Result;
use jiff::civil::{Date, Time};
use jiff::ZonedDateTime;
use rusqlite::{Connection, params};
use serde::Serialize;
use ts_rs::TS;

use crate::calendar::read_occurrences;
use crate::inbox::{InboxFilters, InboxRow, read_inbox_screen};
use crate::notes::{NoteRow, read_notes_screen};
use crate::time_labels::day_label;
use crate::todos::read_typed_todo;

const MOST_SHOWN_PER_KIND: usize = 3;

#[derive(Debug, Clone, PartialEq, Serialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct QuickCapture {
    /// The words without the day and time: "Call Anna".
    pub title: String,
    /// "2026-12-04", when a day or a time was typed.
    pub day: Option<String>,
    /// "10:00", when a time was typed.
    pub time: Option<String>,
    /// The moment of `day` and `time`, for a reminder.
    pub starts_at: Option<i64>,
    /// "Friday 4 December, 10:00"
    pub when_label: String,
    /// "Free then", or "Busy then: Design review"; empty without a time.
    pub calendar_label: String,
    pub mail: Vec<InboxRow>,
    pub mail_count: u32,
    pub todos: Vec<FoundTodo>,
    pub notes: Vec<NoteRow>,
}

#[derive(Debug, Clone, PartialEq, Serialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct FoundTodo {
    pub todo_id: String,
    pub title: String,
    pub due_label: String,
}

pub fn read_quick_capture(connection: &Connection, typed: &str, now: &ZonedDateTime) -> Result<QuickCapture> {
    let (words_without_time, time) = take_time(typed);
    let typed_todo = read_typed_todo(connection, &words_without_time, now)?;
    let today = now.date();
    let day = match (typed_todo.due_on.as_deref(), time) {
        (Some(day), _) => Some(day.parse::<Date>()?),
        (None, Some(time)) if time > now.time() => Some(today),
        (None, Some(_)) => Some(today.tomorrow()?),
        (None, None) => None,
    };
    let starts_at = match (day, time) {
        (Some(day), Some(time)) => Some(day.to_datetime(time).to_zoned_datetime(now.time_zone().clone())?.timestamp().as_second()),
        _ => None,
    };
    let when_label = match (day, time) {
        (Some(day), Some(time)) => format!("{}, {}", long_day_label(day, today), time.strftime("%H:%M")),
        (Some(day), None) => long_day_label(day, today),
        _ => String::new(),
    };
    let calendar_label = match starts_at {
        Some(starts_at) => busy_label(connection, starts_at, now)?,
        None => String::new(),
    };

    let search = words_to_search_for(&typed_todo.title);
    let (mail, mail_count) = if search.is_empty() {
        (Vec::new(), 0)
    } else {
        let filters = InboxFilters {
            search_text: search.clone(),
            ..InboxFilters::default()
        };
        let screen = read_inbox_screen(connection, &filters, 0, MOST_SHOWN_PER_KIND as u32, now)?;
        (screen.rows, screen.conversation_count)
    };
    let (todos, notes) = if search.is_empty() {
        (Vec::new(), Vec::new())
    } else {
        let notes = read_notes_screen(connection, &search, now)?
            .groups
            .into_iter()
            .flat_map(|group| group.rows)
            .take(MOST_SHOWN_PER_KIND)
            .collect();
        (read_open_todos_titled(connection, &search, today)?, notes)
    };

    Ok(QuickCapture {
        title: typed_todo.title,
        day: day.map(|day| day.to_string()),
        time: time.map(|time| time.strftime("%H:%M").to_string()),
        starts_at,
        when_label,
        calendar_label,
        mail,
        mail_count,
        todos,
        notes,
    })
}

/// Takes the time out of the typed words: "at 15", "10:30", "3pm", or an hour
/// right after a day ("tomorrow 10").
fn take_time(typed: &str) -> (String, Option<Time>) {
    let mut words: Vec<&str> = typed.split_whitespace().collect();
    for position in 0..words.len() {
        let word = words[position].to_lowercase();
        let previous = position.checked_sub(1).map(|before| words[before].to_lowercase());
        let follows_at = previous.as_deref() == Some("at");
        let follows_a_day = previous.as_deref().is_some_and(is_day_word);
        let time = if word.contains(':') || word.ends_with("am") || word.ends_with("pm") || follows_at || follows_a_day {
            time_written_as(&word)
        } else {
            None
        };
        if let Some(time) = time {
            words.remove(position);
            if follows_at {
                words.remove(position - 1);
            }
            return (words.join(" "), Some(time));
        }
    }
    (typed.to_owned(), None)
}

fn is_day_word(word: &str) -> bool {
    word == "today"
        || word == "tomorrow"
        || ["monday", "tuesday", "wednesday", "thursday", "friday", "saturday", "sunday"]
            .iter()
            .any(|day| word.len() >= 3 && day.starts_with(word))
}

/// "10", "10:30", "3pm", "11am"
fn time_written_as(word: &str) -> Option<Time> {
    let (digits, add_hours) = if let Some(digits) = word.strip_suffix("pm") {
        (digits, 12)
    } else if let Some(digits) = word.strip_suffix("am") {
        (digits, 0)
    } else {
        (word, 0)
    };
    let (hour, minute) = match digits.split_once(':') {
        Some((hour, minute)) => (hour.parse::<i8>().ok()?, minute.parse::<i8>().ok()?),
        None => (digits.parse::<i8>().ok()?, 0),
    };
    let hour = if add_hours == 12 && hour < 12 { hour + 12 } else { hour };
    Time::new(hour, minute, 0, 0).ok()
}

/// "Today", "Tomorrow", else "Friday 4 December".
fn long_day_label(day: Date, today: Date) -> String {
    match day_label(day, today).as_str() {
        label @ ("Today" | "Tomorrow") => label.to_owned(),
        _ => day.strftime("%A %-d %B").to_string(),
    }
}

fn busy_label(connection: &Connection, starts_at: i64, now: &ZonedDateTime) -> Result<String> {
    let half_an_hour_later = starts_at + 30 * 60;
    let busy_with = read_occurrences(connection, starts_at, half_an_hour_later, now)?
        .into_iter()
        .find(|occurrence| !occurrence.is_all_day && occurrence.ends_at > starts_at);
    Ok(match busy_with {
        Some(occurrence) => format!("Busy then: {}", occurrence.title),
        None => "Free then".to_owned(),
    })
}

/// The names in what was typed ("call Anna" finds Anna), or all of it when it names nobody.
/// A single letter searches nothing: it matches most of a mailbox.
fn words_to_search_for(title: &str) -> String {
    let words: Vec<&str> = title.split_whitespace().collect();
    let names: Vec<&str> = words
        .iter()
        .skip(1)
        .copied()
        .filter(|word| word.chars().next().is_some_and(char::is_uppercase))
        .collect();
    let search = if names.is_empty() { words.join(" ") } else { names.join(" ") };
    if search.chars().count() < 2 { String::new() } else { search }
}

fn read_open_todos_titled(connection: &Connection, search: &str, today: Date) -> Result<Vec<FoundTodo>> {
    let mut statement = connection.prepare(
        "SELECT id, title, due_on FROM todos
         WHERE deleted_at IS NULL AND done_at IS NULL AND title LIKE '%' || ?1 || '%'
         ORDER BY coalesce(due_on, '9999') LIMIT ?2",
    )?;
    let todos = statement
        .query_map(params![search, MOST_SHOWN_PER_KIND as i64], |row| {
            let due_on: Option<String> = row.get(2)?;
            Ok(FoundTodo {
                todo_id: row.get(0)?,
                title: row.get(1)?,
                due_label: due_on
                    .and_then(|day| day.parse::<Date>().ok())
                    .map(|day| day_label(day, today))
                    .unwrap_or_default(),
            })
        })?
        .collect::<rusqlite::Result<Vec<_>>>()?;
    Ok(todos)
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn a_time_is_taken_out_of_the_typed_words() {
        assert_eq!(take_time("call Anna tomorrow 10"), ("call Anna tomorrow".to_owned(), Time::new(10, 0, 0, 0).ok()));
        assert_eq!(take_time("call Anna at 15"), ("call Anna".to_owned(), Time::new(15, 0, 0, 0).ok()));
        assert_eq!(take_time("lunch 12:30 friday"), ("lunch friday".to_owned(), Time::new(12, 30, 0, 0).ok()));
        assert_eq!(take_time("gym 7pm"), ("gym".to_owned(), Time::new(19, 0, 0, 0).ok()));
        assert_eq!(take_time("buy 2 lemons"), ("buy 2 lemons".to_owned(), None));
    }

    #[test]
    fn names_are_searched_for() {
        assert_eq!(words_to_search_for("call Anna"), "Anna");
        assert_eq!(words_to_search_for("Anna"), "Anna");
        assert_eq!(words_to_search_for("call anna"), "call anna");
        assert_eq!(words_to_search_for("c"), "");
    }
}
