//! Notes are rich text documents from the editor (ProseMirror JSON). Their
//! checklist items and "TODO:" lines are to-dos: saving a note adds, renames
//! and removes them to match its lines, and a ticked box ticks its to-do. The
//! to-do is where "done" is kept, so a note is shown with each box as its
//! to-do is.

use anyhow::Result;
use jiff::ZonedDateTime;
use rusqlite::{Connection, OptionalExtension, params};
use serde::Serialize;
use serde_json::{Value, json};
use ts_rs::TS;
use ulid::Ulid;

use crate::time_labels::{day_label, day_section_label, short_time_label};
use crate::todos::{SourceEmail, read_source_email};

#[derive(Debug, Clone, PartialEq, Serialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct NotesScreen {
    /// By when they last changed: Today, Yesterday, Earlier this week, then by month.
    pub groups: Vec<NoteGroup>,
    pub note_count: u32,
}

#[derive(Debug, Clone, PartialEq, Serialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct NoteGroup {
    pub title: String,
    pub rows: Vec<NoteRow>,
}

#[derive(Debug, Clone, PartialEq, Serialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct NoteRow {
    pub note_id: String,
    pub title: String,
    /// The lines after the title.
    pub preview: String,
    /// Who sent the email the note is about.
    pub email_sender: String,
    /// "1/3" when it has to-dos.
    pub todos_label: String,
    pub time_label: String,
}

#[derive(Debug, Clone, PartialEq, Serialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct NoteDetail {
    pub note_id: String,
    pub title: String,
    /// The editor's document as JSON, each box ticked as its to-do is.
    pub document: String,
    pub email: Option<SourceEmail>,
    pub todos: Vec<NoteTodo>,
    pub changed_label: String,
}

#[derive(Debug, Clone, PartialEq, Serialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct NoteTodo {
    pub todo_id: String,
    pub title: String,
    pub due_label: String,
    pub is_done: bool,
}

/// A to-do line of a note: a checklist item, or a line starting with "TODO:".
#[derive(Debug, Clone, PartialEq)]
struct TodoLine {
    title: String,
    /// Whether its box is ticked; `None` for a "TODO:" line, which has no box.
    is_ticked: Option<bool>,
}

pub fn read_notes_screen(connection: &Connection, search: &str, now: &ZonedDateTime) -> Result<NotesScreen> {
    let mut statement = connection.prepare(
        "SELECT notes.id, notes.title, notes.text, coalesce(messages.sender_name, ''), notes.updated_at,
                (SELECT count(*) FROM todos WHERE note_id = notes.id AND deleted_at IS NULL AND done_at IS NOT NULL),
                (SELECT count(*) FROM todos WHERE note_id = notes.id AND deleted_at IS NULL)
         FROM notes LEFT JOIN messages ON messages.id = notes.message_id
         WHERE notes.deleted_at IS NULL AND notes.text LIKE '%' || ?1 || '%'
         ORDER BY notes.updated_at DESC",
    )?;
    let mut groups: Vec<NoteGroup> = Vec::new();
    let rows = statement.query_map(params![search.trim()], |row| {
        let text: String = row.get(2)?;
        let updated_at: i64 = row.get(4)?;
        let todos_done: u32 = row.get(5)?;
        let todos: u32 = row.get(6)?;
        Ok((
            day_section_label(updated_at, now),
            NoteRow {
                note_id: row.get(0)?,
                title: row.get(1)?,
                preview: text
                    .lines()
                    .skip(1)
                    .filter(|line| !line.trim().is_empty())
                    .collect::<Vec<_>>()
                    .join(" · "),
                email_sender: row.get(3)?,
                todos_label: if todos > 0 {
                    format!("{todos_done}/{todos}")
                } else {
                    String::new()
                },
                time_label: short_time_label(updated_at, now),
            },
        ))
    })?;
    let mut note_count = 0;
    for row in rows {
        let (group_title, note_row) = row?;
        note_count += 1;
        match groups.last_mut() {
            Some(group) if group.title == group_title => group.rows.push(note_row),
            _ => groups.push(NoteGroup {
                title: group_title,
                rows: vec![note_row],
            }),
        }
    }
    Ok(NotesScreen { groups, note_count })
}

pub fn read_note_detail(connection: &Connection, note_id: &str, now: &ZonedDateTime) -> Result<Option<NoteDetail>> {
    let note = connection
        .query_row(
            "SELECT document, title, message_id, updated_at FROM notes WHERE id = ?1 AND deleted_at IS NULL",
            params![note_id],
            |row| {
                Ok((
                    row.get::<_, String>(0)?,
                    row.get::<_, String>(1)?,
                    row.get::<_, Option<String>>(2)?,
                    row.get::<_, i64>(3)?,
                ))
            },
        )
        .optional()?;
    let Some((document, title, message_id, updated_at)) = note else {
        return Ok(None);
    };
    let todos = read_note_todos(connection, note_id, now)?;
    let mut document: Value = serde_json::from_str(&document)?;
    let mut line_index = 0;
    visit_todo_lines(&mut document, &mut |node, line| {
        let todo_of_line = todos.iter().find(|(_, note_line, _)| *note_line == line_index);
        if let (Some((_, _, todo)), Some(_)) = (todo_of_line, line.is_ticked) {
            node["attrs"]["checked"] = json!(todo.is_done);
        }
        line_index += 1;
    });
    Ok(Some(NoteDetail {
        note_id: note_id.to_owned(),
        title,
        document: document.to_string(),
        email: match message_id {
            Some(message_id) => read_source_email(connection, &message_id, now)?,
            None => None,
        },
        todos: todos
            .into_iter()
            .filter(|(is_deleted, _, _)| !is_deleted)
            .map(|(_, _, todo)| todo)
            .collect(),
        changed_label: short_time_label(updated_at, now),
    }))
}

/// The note's to-dos in line order, each with whether it was deleted in To-do and its line.
fn read_note_todos(connection: &Connection, note_id: &str, now: &ZonedDateTime) -> Result<Vec<(bool, i64, NoteTodo)>> {
    let mut statement = connection.prepare(
        "SELECT id, title, due_on, done_at IS NOT NULL, deleted_at IS NOT NULL, note_line
         FROM todos WHERE note_id = ?1 ORDER BY note_line",
    )?;
    let todos = statement
        .query_map(params![note_id], |row| {
            let due_on: Option<String> = row.get(2)?;
            Ok((
                row.get(4)?,
                row.get(5)?,
                NoteTodo {
                    todo_id: row.get(0)?,
                    title: row.get(1)?,
                    due_label: due_on
                        .and_then(|day| day.parse().ok())
                        .map(|day| day_label(day, now.date()))
                        .unwrap_or_default(),
                    is_done: row.get(3)?,
                },
            ))
        })?
        .collect::<rusqlite::Result<Vec<_>>>()?;
    Ok(todos)
}

/// Starts a note, about an email when given one: its subject is the title,
/// and a passage of it the person picked is quoted under it.
pub fn start_note(
    connection: &Connection,
    from_message_id: Option<&str>,
    passage: &str,
    now: &ZonedDateTime,
) -> Result<String> {
    let subject: String = match from_message_id {
        Some(message_id) => connection.query_row(
            "SELECT subject FROM messages WHERE id = ?1",
            params![message_id],
            |row| row.get(0),
        )?,
        None => String::new(),
    };
    let mut blocks = vec![text_block("heading", json!({ "level": 1 }), subject.trim())];
    for paragraph in passage
        .split("\n\n")
        .map(str::trim)
        .filter(|paragraph| !paragraph.is_empty())
    {
        blocks.push(json!({ "type": "blockquote", "content": [text_block("paragraph", Value::Null, paragraph)] }));
    }
    blocks.push(text_block("paragraph", Value::Null, ""));
    let note_id = Ulid::generate().to_string();
    connection.execute(
        "INSERT INTO notes (id, document, message_id, created_at, updated_at) VALUES (?1, '{}', ?2, ?3, ?3)",
        params![note_id, from_message_id, now.timestamp().as_second()],
    )?;
    save_note(
        connection,
        &note_id,
        &json!({ "type": "doc", "content": blocks }).to_string(),
        now,
    )?;
    Ok(note_id)
}

fn text_block(kind: &str, attrs: Value, text: &str) -> Value {
    let mut block = json!({ "type": kind });
    if !attrs.is_null() {
        block["attrs"] = attrs;
    }
    if !text.is_empty() {
        block["content"] = json!([{ "type": "text", "text": text }]);
    }
    block
}

/// Keeps the document, and makes the note's to-dos match its to-do lines.
pub fn save_note(connection: &Connection, note_id: &str, document: &str, now: &ZonedDateTime) -> Result<()> {
    let mut parsed: Value = serde_json::from_str(document)?;
    let lines_of_text = lines_of_text(&parsed);
    let title = lines_of_text
        .iter()
        .find(|line| !line.trim().is_empty())
        .map(|line| line.trim().to_owned())
        .unwrap_or_else(|| "New note".to_owned());
    let mut todo_lines = Vec::new();
    visit_todo_lines(&mut parsed, &mut |_, line| todo_lines.push(line));
    connection.execute(
        "UPDATE notes SET document = ?2, title = ?3, text = ?4, updated_at = ?5 WHERE id = ?1",
        params![
            note_id,
            document,
            title,
            lines_of_text.join("\n"),
            now.timestamp().as_second()
        ],
    )?;
    make_todos_match_lines(connection, note_id, &todo_lines, now)
}

/// Each line keeps its to-do: first the to-do with the same title, then, for
/// a line that changed, the next to-do no line kept, which it renames. To-dos
/// left over lost their line and go; lines left over get a new to-do.
fn make_todos_match_lines(
    connection: &Connection,
    note_id: &str,
    lines: &[TodoLine],
    now: &ZonedDateTime,
) -> Result<()> {
    let mut statement =
        connection.prepare("SELECT id, title, done_at IS NOT NULL FROM todos WHERE note_id = ?1 ORDER BY note_line")?;
    let todos = statement
        .query_map(params![note_id], |row| {
            Ok((
                row.get::<_, String>(0)?,
                row.get::<_, String>(1)?,
                row.get::<_, bool>(2)?,
            ))
        })?
        .collect::<rusqlite::Result<Vec<_>>>()?;
    let mut is_kept = vec![false; todos.len()];
    let mut todo_of_line: Vec<Option<usize>> = vec![None; lines.len()];
    for (line_index, line) in lines.iter().enumerate() {
        let same_title = (0..todos.len()).find(|&todo_index| !is_kept[todo_index] && todos[todo_index].1 == line.title);
        if let Some(todo_index) = same_title {
            is_kept[todo_index] = true;
            todo_of_line[line_index] = Some(todo_index);
        }
    }
    for todo_of_this_line in todo_of_line.iter_mut().filter(|todo_index| todo_index.is_none()) {
        if let Some(todo_index) = (0..todos.len()).find(|&todo_index| !is_kept[todo_index]) {
            is_kept[todo_index] = true;
            *todo_of_this_line = Some(todo_index);
        }
    }

    let now_seconds = now.timestamp().as_second();
    let message_id: Option<String> =
        connection.query_row("SELECT message_id FROM notes WHERE id = ?1", params![note_id], |row| {
            row.get(0)
        })?;
    for (line_index, (line, todo_index)) in lines.iter().zip(&todo_of_line).enumerate() {
        match todo_index {
            Some(todo_index) => {
                let (todo_id, _, is_done) = &todos[*todo_index];
                connection.execute(
                    "UPDATE todos SET title = ?2, note_line = ?3 WHERE id = ?1",
                    params![todo_id, line.title, line_index as i64],
                )?;
                if let Some(is_ticked) = line.is_ticked
                    && is_ticked != *is_done
                {
                    connection.execute(
                        "UPDATE todos SET done_at = ?2 WHERE id = ?1",
                        params![todo_id, is_ticked.then_some(now_seconds)],
                    )?;
                }
            }
            None => {
                connection.execute(
                    "INSERT INTO todos (id, title, from_message_id, note_id, note_line, done_at, created_at)
                     VALUES (?1, ?2, ?3, ?4, ?5, ?6, ?7)",
                    params![
                        Ulid::generate().to_string(),
                        line.title,
                        message_id,
                        note_id,
                        line_index as i64,
                        (line.is_ticked == Some(true)).then_some(now_seconds),
                        now_seconds
                    ],
                )?;
            }
        }
    }
    for ((todo_id, _, _), is_kept) in todos.iter().zip(is_kept) {
        if !is_kept {
            connection.execute("DELETE FROM todos WHERE id = ?1", params![todo_id])?;
        }
    }
    Ok(())
}

/// Calls `visit` with each to-do line and its node, in the order they come.
fn visit_todo_lines(node: &mut Value, visit: &mut impl FnMut(&mut Value, TodoLine)) {
    match node["type"].as_str() {
        Some("taskItem") => {
            let title = node["content"].get(0).map(text_of).unwrap_or_default();
            let is_ticked = node["attrs"]["checked"].as_bool().unwrap_or(false);
            if !title.trim().is_empty() {
                visit(
                    node,
                    TodoLine {
                        title: title.trim().to_owned(),
                        is_ticked: Some(is_ticked),
                    },
                );
            }
            if let Some(children) = node["content"].as_array_mut() {
                children
                    .iter_mut()
                    .skip(1)
                    .for_each(|child| visit_todo_lines(child, visit));
            }
        }
        Some("paragraph" | "heading") => {
            let text = text_of(node);
            let text = text.trim();
            let is_todo_line = text.get(..5).is_some_and(|start| start.eq_ignore_ascii_case("todo:"));
            if is_todo_line && !text[5..].trim().is_empty() {
                let title = text[5..].trim().to_owned();
                visit(node, TodoLine { title, is_ticked: None });
            }
        }
        _ => {
            if let Some(children) = node["content"].as_array_mut() {
                children.iter_mut().for_each(|child| visit_todo_lines(child, visit));
            }
        }
    }
}

fn text_of(node: &Value) -> String {
    match node["type"].as_str() {
        Some("text") => node["text"].as_str().unwrap_or_default().to_owned(),
        Some("hardBreak") => " ".to_owned(),
        _ => node["content"]
            .as_array()
            .map(|children| children.iter().map(text_of).collect())
            .unwrap_or_default(),
    }
}

/// The text of every paragraph, heading and item, one per line.
fn lines_of_text(node: &Value) -> Vec<String> {
    match node["type"].as_str() {
        Some("paragraph" | "heading" | "codeBlock") => vec![text_of(node)],
        _ => node["content"]
            .as_array()
            .map(|children| children.iter().flat_map(lines_of_text).collect())
            .unwrap_or_default(),
    }
}

/// The notes about an email, as (note id, title).
pub fn notes_about_conversation(connection: &Connection, conversation_id: &str) -> Result<Vec<(String, String)>> {
    let mut statement = connection.prepare(
        "SELECT id, title FROM notes
         WHERE deleted_at IS NULL AND message_id IN (SELECT id FROM messages WHERE conversation_id = ?1)
         ORDER BY created_at",
    )?;
    let notes = statement
        .query_map(params![conversation_id], |row| Ok((row.get(0)?, row.get(1)?)))?
        .collect::<rusqlite::Result<Vec<_>>>()?;
    Ok(notes)
}

#[cfg(test)]
mod tests {
    use super::*;

    fn thursday_morning() -> ZonedDateTime {
        "2026-12-03T09:00:00[Europe/Rome]".parse().unwrap()
    }

    fn new_database() -> Connection {
        let mut connection = Connection::open_in_memory().unwrap();
        crate::database::bring_schema_up_to_date(&mut connection).unwrap();
        connection
    }

    fn checklist(items: &[(&str, bool)]) -> Value {
        json!({
            "type": "taskList",
            "content": items.iter().map(|(text, checked)| json!({
                "type": "taskItem",
                "attrs": { "checked": checked },
                "content": [{ "type": "paragraph", "content": [{ "type": "text", "text": text }] }],
            })).collect::<Vec<_>>(),
        })
    }

    fn document(blocks: Vec<Value>) -> String {
        json!({ "type": "doc", "content": blocks }).to_string()
    }

    fn paragraph(text: &str) -> Value {
        text_block("paragraph", Value::Null, text)
    }

    fn todo_titles(connection: &Connection) -> Vec<(String, bool)> {
        let mut statement = connection
            .prepare("SELECT title, done_at IS NOT NULL FROM todos WHERE deleted_at IS NULL ORDER BY note_line")
            .unwrap();
        statement
            .query_map([], |row| Ok((row.get(0)?, row.get(1)?)))
            .unwrap()
            .collect::<rusqlite::Result<_>>()
            .unwrap()
    }

    #[test]
    fn checklist_items_and_todo_lines_become_todos_that_follow_their_lines() {
        let connection = new_database();
        let now = thursday_morning();
        let note_id = start_note(&connection, None, "", &now).unwrap();
        let first = document(vec![
            paragraph("Call with Kiko"),
            checklist(&[("Ask Paolo about the test window", false), ("Send the timeline", false)]),
            paragraph("TODO: confirm the launch date"),
            paragraph("Not a todo: this line"),
        ]);
        save_note(&connection, &note_id, &first, &now).unwrap();
        assert_eq!(
            todo_titles(&connection),
            [
                ("Ask Paolo about the test window".to_owned(), false),
                ("Send the timeline".to_owned(), false),
                ("confirm the launch date".to_owned(), false),
            ]
        );
        let todo_ids: Vec<String> = connection
            .prepare("SELECT id FROM todos ORDER BY note_line")
            .unwrap()
            .query_map([], |row| row.get(0))
            .unwrap()
            .collect::<rusqlite::Result<_>>()
            .unwrap();

        let edited = document(vec![
            paragraph("Call with Kiko"),
            checklist(&[
                ("Ask Paolo about the test window", true),
                ("Send the revised timeline", false),
            ]),
        ]);
        save_note(&connection, &note_id, &edited, &now).unwrap();
        assert_eq!(
            todo_titles(&connection),
            [
                ("Ask Paolo about the test window".to_owned(), true),
                ("Send the revised timeline".to_owned(), false),
            ]
        );
        let kept_ids: Vec<String> = connection
            .prepare("SELECT id FROM todos ORDER BY note_line")
            .unwrap()
            .query_map([], |row| row.get(0))
            .unwrap()
            .collect::<rusqlite::Result<_>>()
            .unwrap();
        assert_eq!(kept_ids, todo_ids[..2]);
    }

    #[test]
    fn a_todo_ticked_in_todo_shows_ticked_in_its_note() {
        let connection = new_database();
        let now = thursday_morning();
        let note_id = start_note(&connection, None, "", &now).unwrap();
        let note = document(vec![paragraph("Plans"), checklist(&[("Book the hall", false)])]);
        save_note(&connection, &note_id, &note, &now).unwrap();
        connection.execute("UPDATE todos SET done_at = 1", []).unwrap();

        let detail = read_note_detail(&connection, &note_id, &now).unwrap().unwrap();
        assert!(detail.document.contains(r#""checked":true"#));
        assert_eq!(detail.title, "Plans");
        assert!(detail.todos[0].is_done);
    }
}
