//! A local MCP server (Model Context Protocol, streamable HTTP with plain JSON
//! answers) for Claude Code and Codex on this computer, which reach it through
//! `scritto-mcp`. It listens on 127.0.0.1 only, needs the key, and does only
//! what the person allowed for each account. Nothing is ever sent from here:
//! emails and replies the apps write wait in Scritto for the person.

use std::sync::Arc;

use anyhow::{Context, Result, bail};
use jiff::civil::Date;
use rusqlite::{Connection, params};
use serde_json::{Value, json};
use tokio::io::{AsyncBufReadExt, AsyncReadExt, AsyncWriteExt, BufReader};
use tokio::net::{TcpListener, TcpStream};

use crate::ai_apps::{self, AiPermission, MadeByAnApp, app_label};
use crate::calendar::{day_start, read_occurrences};
use crate::linked::read_linked_to_conversation;
use crate::settings;
use crate::time_labels::full_time_label;
use crate::{DraftChanges, InboxFilters, NewDraft, NewTodo, Scritto, notes};

pub const MCP_PORT: u16 = 47_823;
const LARGEST_REQUEST: usize = 1_000_000;
const PROTOCOL_VERSION: &str = "2025-06-18";

/// What a tool needs the person to have allowed.
#[derive(Clone, Copy, PartialEq)]
enum Needs {
    ReadMail,
    WriteDrafts,
    MakeTodosAndNotes,
    ReadTodosAndNotes,
}

/// The tools as (name, what it needs, description, input schema).
fn tools() -> Vec<(&'static str, Needs, &'static str, Value)> {
    let conversation_id = json!({ "type": "string", "description": "From search_mail" });
    vec![
        (
            "search_mail",
            Needs::ReadMail,
            "Searches the person's mail. Returns conversations, newest first, with their ids.",
            json!({ "type": "object", "properties": {
                "query": { "type": "string", "description": "Words to find in senders, subjects and text" },
                "limit": { "type": "integer", "description": "At most this many conversations (20 if left out)" },
            }, "required": ["query"] }),
        ),
        (
            "read_conversation",
            Needs::ReadMail,
            "Reads every email of a conversation as plain text, with the to-dos, events and notes made from it.",
            json!({ "type": "object", "properties": {
                "conversation_id": conversation_id,
            }, "required": ["conversation_id"] }),
        ),
        (
            "write_reply",
            Needs::WriteDrafts,
            "Drafts a reply to the newest email of a conversation. It waits in the conversation for the person to use, change or drop. It is never sent by this tool.",
            json!({ "type": "object", "properties": {
                "conversation_id": conversation_id,
                "text": { "type": "string", "description": "The reply, plain text, without the quoted email or a signature" },
            }, "required": ["conversation_id", "text"] }),
        ),
        (
            "write_email",
            Needs::WriteDrafts,
            "Writes a new email and opens it in Scritto for the person to check and send. It is never sent by this tool.",
            json!({ "type": "object", "properties": {
                "to": { "type": "string", "description": "Addresses, separated by commas" },
                "cc": { "type": "string" },
                "subject": { "type": "string" },
                "body": { "type": "string", "description": "Plain text" },
            }, "required": ["to", "subject", "body"] }),
        ),
        (
            "add_todo",
            Needs::MakeTodosAndNotes,
            "Adds a to-do, made from a conversation when given one.",
            json!({ "type": "object", "properties": {
                "title": { "type": "string" },
                "due_on": { "type": "string", "description": "A day as YYYY-MM-DD" },
                "conversation_id": conversation_id,
            }, "required": ["title"] }),
        ),
        (
            "write_note",
            Needs::MakeTodosAndNotes,
            "Writes a note, about a conversation when given one. Lines starting with TODO: become to-dos.",
            json!({ "type": "object", "properties": {
                "title": { "type": "string" },
                "text": { "type": "string", "description": "Plain text, one paragraph per line" },
                "conversation_id": conversation_id,
            }, "required": ["title", "text"] }),
        ),
        (
            "list_todos",
            Needs::ReadTodosAndNotes,
            "Lists the open to-dos with when they are due.",
            json!({ "type": "object", "properties": {} }),
        ),
        (
            "read_note",
            Needs::ReadTodosAndNotes,
            "Reads a note as plain text.",
            json!({ "type": "object", "properties": {
                "note_id": { "type": "string", "description": "From read_conversation" },
            }, "required": ["note_id"] }),
        ),
        (
            "list_events",
            Needs::ReadTodosAndNotes,
            "Lists the calendar's events from one day to another.",
            json!({ "type": "object", "properties": {
                "from": { "type": "string", "description": "First day, YYYY-MM-DD" },
                "until": { "type": "string", "description": "Last day, YYYY-MM-DD" },
            }, "required": ["from", "until"] }),
        ),
    ]
}

/// Whether the person allowed it for at least one account.
fn is_allowed(connection: &Connection, needs: Needs) -> Result<bool> {
    let permission = match needs {
        Needs::ReadMail => AiPermission::Read,
        Needs::WriteDrafts => AiPermission::Draft,
        Needs::MakeTodosAndNotes => AiPermission::Plan,
        Needs::ReadTodosAndNotes => return settings::is_on(connection, "ai_read_plans"),
    };
    Ok(!ai_apps::accounts_that_allow(connection, permission)?.is_empty())
}

pub async fn serve(scritto: Arc<Scritto>, listener: TcpListener) {
    while let Ok((stream, _)) = listener.accept().await {
        let scritto = Arc::clone(&scritto);
        tokio::spawn(async move { answer_connection(&scritto, stream).await });
    }
}

struct Request {
    method: String,
    path: String,
    authorization: String,
    origin: String,
    session_id: String,
    body: Vec<u8>,
}

struct Answer {
    status: &'static str,
    /// Empty for a notification.
    body: String,
    /// Given on initialize, for the app to send back with every call.
    session_id: Option<String>,
}

impl Answer {
    fn empty(status: &'static str) -> Answer {
        Answer {
            status,
            body: String::new(),
            session_id: None,
        }
    }
}

async fn answer_connection(scritto: &Scritto, stream: TcpStream) {
    let mut reader = BufReader::new(stream);
    let Ok(request) = read_request(&mut reader).await else {
        return;
    };
    let answer = answer(scritto, &request);
    let mut head = format!("HTTP/1.1 {}\r\n", answer.status);
    if !answer.body.is_empty() {
        head.push_str("Content-Type: application/json\r\n");
    }
    if let Some(session_id) = &answer.session_id {
        head.push_str(&format!("Mcp-Session-Id: {session_id}\r\n"));
    }
    head.push_str(&format!(
        "Content-Length: {}\r\nConnection: close\r\n\r\n",
        answer.body.len()
    ));
    let stream = reader.get_mut();
    let _ = stream.write_all(head.as_bytes()).await;
    let _ = stream.write_all(answer.body.as_bytes()).await;
}

async fn read_request(reader: &mut BufReader<TcpStream>) -> Result<Request> {
    let mut request_line = String::new();
    reader.read_line(&mut request_line).await?;
    let mut parts = request_line.split_whitespace();
    let method = parts.next().unwrap_or_default().to_owned();
    let path = parts.next().unwrap_or_default().to_owned();
    let mut authorization = String::new();
    let mut origin = String::new();
    let mut session_id = String::new();
    let mut length = 0;
    loop {
        let mut line = String::new();
        reader.read_line(&mut line).await?;
        let line = line.trim_end();
        if line.is_empty() {
            break;
        }
        let Some((name, value)) = line.split_once(':') else {
            continue;
        };
        match name.trim().to_ascii_lowercase().as_str() {
            "authorization" => authorization = value.trim().to_owned(),
            "origin" => origin = value.trim().to_owned(),
            "mcp-session-id" => session_id = value.trim().to_owned(),
            "content-length" => length = value.trim().parse()?,
            _ => {}
        }
    }
    if length > LARGEST_REQUEST {
        bail!("request too large");
    }
    let mut body = vec![0; length];
    reader.read_exact(&mut body).await?;
    Ok(Request {
        method,
        path,
        authorization,
        origin,
        session_id,
        body,
    })
}

fn answer(scritto: &Scritto, request: &Request) -> Answer {
    // A web page in the browser could otherwise reach this server.
    let from_this_computer = request.origin.is_empty()
        || request.origin.starts_with("http://127.0.0.1")
        || request.origin.starts_with("http://localhost");
    if !from_this_computer {
        return Answer::empty("403 Forbidden");
    }
    if request.path != "/mcp" {
        return Answer::empty("404 Not Found");
    }
    if request.method != "POST" {
        return Answer::empty("405 Method Not Allowed");
    }
    let key = settings::read_text(&scritto.screens(), "mcp_key")
        .ok()
        .flatten()
        .unwrap_or_default();
    if key.is_empty() || request.authorization != format!("Bearer {key}") {
        return Answer::empty("401 Unauthorized");
    }
    let Ok(message) = serde_json::from_slice::<Value>(&request.body) else {
        return Answer::empty("400 Bad Request");
    };
    let Some(id) = message.get("id") else {
        return Answer::empty("202 Accepted");
    };
    let mut session_id = None;
    let method = message["method"].as_str().unwrap_or_default();
    let result = match method {
        "initialize" => {
            let client_name = message["params"]["clientInfo"]["name"].as_str().unwrap_or_default();
            let _ = ai_apps::record_app_used(&scritto.changes(), client_name, &scritto.now());
            scritto.announce_change();
            session_id = Some(session_id_for(client_name));
            json!({
                "protocolVersion": message["params"]["protocolVersion"].as_str().unwrap_or(PROTOCOL_VERSION),
                "capabilities": { "tools": {} },
                "serverInfo": { "name": "Scritto", "version": env!("CARGO_PKG_VERSION") },
                "instructions": "The person's mail, to-dos, notes and calendar in Scritto, as far as they allowed. Nothing you write is sent: it waits in Scritto for the person.",
            })
        }
        "ping" => json!({}),
        "tools/list" => json!({ "tools": allowed_tools(&scritto.screens()) }),
        "tools/call" => {
            let client_name = client_name_in(&request.session_id);
            let _ = ai_apps::record_app_used(&scritto.changes(), &client_name, &scritto.now());
            call_tool(scritto, &app_label(&client_name), &message["params"])
        }
        _ => {
            let error = json!({ "jsonrpc": "2.0", "id": id, "error": { "code": -32601, "message": "Unknown method" } });
            return Answer {
                status: "200 OK",
                body: error.to_string(),
                session_id: None,
            };
        }
    };
    Answer {
        status: "200 OK",
        body: json!({ "jsonrpc": "2.0", "id": id, "result": result }).to_string(),
        session_id,
    }
}

/// The session id carries the app's own name, so every call says which app made it.
fn session_id_for(client_name: &str) -> String {
    let name: String = client_name
        .chars()
        .filter(|character| character.is_ascii_alphanumeric() || *character == '-')
        .collect();
    format!("{name}.{}", ulid::Ulid::generate())
}

fn client_name_in(session_id: &str) -> String {
    session_id
        .rsplit_once('.')
        .map(|(name, _)| name.to_owned())
        .unwrap_or_default()
}

fn allowed_tools(connection: &Connection) -> Vec<Value> {
    tools()
        .into_iter()
        .filter(|(_, needs, ..)| is_allowed(connection, *needs).unwrap_or(false))
        .map(|(name, _, description, input_schema)| {
            json!({ "name": name, "description": description, "inputSchema": input_schema })
        })
        .collect()
}

fn call_tool(scritto: &Scritto, app_name: &str, params: &Value) -> Value {
    let name = params["name"].as_str().unwrap_or_default();
    let arguments = &params["arguments"];
    let needs = tools()
        .into_iter()
        .find(|(tool, ..)| *tool == name)
        .map(|(_, needs, ..)| needs);
    let is_allowed = needs.map(|needs| is_allowed(&scritto.screens(), needs).unwrap_or(false));
    let outcome = match is_allowed {
        None => Err(anyhow::anyhow!("There is no tool called {name}.")),
        Some(false) => Err(anyhow::anyhow!("The person switched this off in Scritto.")),
        Some(true) => run_tool(scritto, app_name, name, arguments),
    };
    let (text, is_error) = match outcome {
        Ok(text) => (text, false),
        Err(problem) => (problem.to_string(), true),
    };
    json!({ "content": [{ "type": "text", "text": text }], "isError": is_error })
}

fn run_tool(scritto: &Scritto, app_name: &str, name: &str, arguments: &Value) -> Result<String> {
    let text = |name: &str| arguments[name].as_str().unwrap_or_default().to_owned();
    let conversation_id = Some(text("conversation_id")).filter(|id| !id.is_empty());
    let answer = match name {
        "search_mail" => search_mail(scritto, &text("query"), arguments["limit"].as_u64().unwrap_or(20)),
        "read_conversation" => read_conversation(scritto, &text("conversation_id")),
        "write_reply" => write_reply(scritto, app_name, &text("conversation_id"), &text("text")),
        "write_email" => write_email(scritto, &text("to"), &text("cc"), &text("subject"), &text("body")),
        "add_todo" => add_todo(
            scritto,
            app_name,
            &text("title"),
            &text("due_on"),
            conversation_id.as_deref(),
        ),
        "write_note" => write_note(
            scritto,
            app_name,
            &text("title"),
            &text("text"),
            conversation_id.as_deref(),
        ),
        "list_todos" => list_todos(scritto),
        "read_note" => read_note(scritto, &text("note_id")),
        "list_events" => list_events(scritto, &text("from"), &text("until")),
        _ => bail!("There is no tool called {name}."),
    };
    scritto.announce_change();
    answer
}

struct ConversationFacts {
    account_id: String,
    subject: String,
    newest_message_id: String,
    newest_sender_name: String,
}

/// Fails unless the conversation's account allows `permission`.
fn conversation_allowing(
    scritto: &Scritto,
    conversation_id: &str,
    permission: AiPermission,
) -> Result<ConversationFacts> {
    let connection = scritto.screens();
    let facts = connection
        .query_row(
            "SELECT account_id, subject, id, sender_name FROM messages
             WHERE conversation_id = ?1 ORDER BY received_at DESC LIMIT 1",
            params![conversation_id],
            |row| {
                Ok(ConversationFacts {
                    account_id: row.get(0)?,
                    subject: row.get(1)?,
                    newest_message_id: row.get(2)?,
                    newest_sender_name: row.get(3)?,
                })
            },
        )
        .context("There is no conversation with this id.")?;
    if !ai_apps::account_allows(&connection, &facts.account_id, permission)? {
        bail!("The person switched this off in Scritto for this account.");
    }
    Ok(facts)
}

fn search_mail(scritto: &Scritto, query: &str, limit: u64) -> Result<String> {
    let readable_account_ids = ai_apps::accounts_that_allow(&scritto.screens(), AiPermission::Read)?;
    let mut lines = Vec::new();
    for account_id in readable_account_ids {
        let filters = InboxFilters {
            search_text: query.to_owned(),
            account_id: Some(account_id),
            ..InboxFilters::default()
        };
        let results = scritto.read_inbox_screen(&filters, 0, limit.clamp(1, 100) as u32)?;
        lines.extend(results.rows.iter().map(|row| {
            format!(
                "conversation_id {} · {} · {} · {} · {}",
                row.conversation_id, row.time_label, row.sender_names, row.subject, row.preview
            )
        }));
    }
    if lines.is_empty() {
        return Ok("Nothing found.".to_owned());
    }
    Ok(lines.join("\n"))
}

fn read_conversation(scritto: &Scritto, conversation_id: &str) -> Result<String> {
    conversation_allowing(scritto, conversation_id, AiPermission::Read)?;
    let now = scritto.now();
    let connection = scritto.screens();
    let mut statement = connection.prepare(
        "SELECT messages.sender_name, messages.sender_address, messages.recipients, messages.received_at,
                messages.subject, message_search.body_text
         FROM messages JOIN message_search ON message_search.message_id = messages.id
         WHERE messages.conversation_id = ?1 ORDER BY messages.received_at",
    )?;
    let emails = statement
        .query_map(params![conversation_id], |row| {
            Ok(format!(
                "From: {} <{}>\nTo: {}\nDate: {}\nSubject: {}\n\n{}",
                row.get::<_, String>(0)?,
                row.get::<_, String>(1)?,
                row.get::<_, String>(2)?,
                full_time_label(row.get(3)?, &now),
                row.get::<_, String>(4)?,
                row.get::<_, String>(5)?,
            ))
        })?
        .collect::<rusqlite::Result<Vec<_>>>()?;
    let mut text = emails.join("\n\n----------\n\n");
    if settings::is_on(&connection, "ai_read_plans")? {
        let linked = read_linked_to_conversation(&connection, conversation_id, &now)?;
        if !linked.is_empty() {
            text.push_str("\n\n----------\n\nMade from this conversation:");
            for item in linked {
                let done = if item.is_done { " (done)" } else { "" };
                text.push_str(&format!(
                    "\n{} {} · {}{done} · {}",
                    item.kind, item.id, item.title, item.detail
                ));
            }
        }
    }
    Ok(text)
}

/// Replaces the reply the apps drafted before in the same conversation.
fn write_reply(scritto: &Scritto, app_name: &str, conversation_id: &str, text: &str) -> Result<String> {
    let facts = conversation_allowing(scritto, conversation_id, AiPermission::Draft)?;
    let now = scritto.now();
    let draft_id = scritto.start_draft(&NewDraft::Reply {
        message_id: facts.newest_message_id.clone(),
        to_everyone: false,
    })?;
    let connection = scritto.changes();
    connection.execute(
        "DELETE FROM drafts WHERE suggested_by != '' AND id != ?1 AND replying_to_message_id IN
             (SELECT id FROM messages WHERE conversation_id = ?2)",
        params![draft_id, conversation_id],
    )?;
    connection.execute(
        "UPDATE drafts SET body = ?2 || body, suggested_by = ?3, suggested_text = ?2 WHERE id = ?1",
        params![draft_id, text.trim(), app_name],
    )?;
    ai_apps::log_activity(
        &connection,
        &MadeByAnApp {
            app_name,
            summary: format!("Drafted a reply to {}", facts.newest_sender_name),
            about: facts.subject,
            made_kind: "draft",
            made_id: &draft_id,
            conversation_id: Some(conversation_id),
        },
        &now,
    )?;
    Ok("The reply waits in the conversation for the person to use. It has not been sent.".to_owned())
}

/// From the first address of an account that allows drafts.
fn write_email(scritto: &Scritto, to: &str, cc: &str, subject: &str, body: &str) -> Result<String> {
    let account_id = ai_apps::accounts_that_allow(&scritto.screens(), AiPermission::Draft)?
        .into_iter()
        .next()
        .context("The person switched this off in Scritto.")?;
    let sender_address_id: String = scritto.screens().query_row(
        "SELECT id FROM sender_addresses WHERE account_id = ?1 ORDER BY id = account_id DESC LIMIT 1",
        params![account_id],
        |row| row.get(0),
    )?;
    let draft_id = scritto.start_draft(&NewDraft::New)?;
    let draft = scritto
        .read_draft_screen(&draft_id)?
        .context("The email couldn't be started.")?;
    scritto.save_draft(
        &draft_id,
        &DraftChanges {
            sender_address_id,
            to: to.to_owned(),
            cc: cc.to_owned(),
            bcc: String::new(),
            subject: subject.to_owned(),
            body: format!("{body}{}", draft.body),
            follow_up_after_days: 0,
        },
    )?;
    scritto.show_draft_to_the_person(&draft_id);
    Ok("The email is open in Scritto for the person to check and send. It has not been sent.".to_owned())
}

fn add_todo(
    scritto: &Scritto,
    app_name: &str,
    title: &str,
    due_on: &str,
    conversation_id: Option<&str>,
) -> Result<String> {
    let facts = conversation_id
        .map(|conversation_id| conversation_allowing(scritto, conversation_id, AiPermission::Plan))
        .transpose()?;
    let todo_id = scritto.add_todo(&NewTodo {
        typed: title.to_owned(),
        list_id: None,
        from_message_id: facts.as_ref().map(|facts| facts.newest_message_id.clone()),
        due_on: Some(due_on.to_owned()).filter(|day| !day.is_empty()),
    })?;
    ai_apps::log_activity(
        &scritto.changes(),
        &MadeByAnApp {
            app_name,
            summary: format!("Added a to-do, {title}"),
            about: facts.map(|facts| facts.subject).unwrap_or_default(),
            made_kind: "todo",
            made_id: &todo_id,
            conversation_id,
        },
        &scritto.now(),
    )?;
    Ok("Added.".to_owned())
}

fn write_note(
    scritto: &Scritto,
    app_name: &str,
    title: &str,
    text: &str,
    conversation_id: Option<&str>,
) -> Result<String> {
    let facts = conversation_id
        .map(|conversation_id| conversation_allowing(scritto, conversation_id, AiPermission::Plan))
        .transpose()?;
    let now = scritto.now();
    let connection = scritto.changes();
    let from_message_id = facts.as_ref().map(|facts| facts.newest_message_id.as_str());
    let note_id = notes::write_note(&connection, from_message_id, title, text, &now)?;
    ai_apps::log_activity(
        &connection,
        &MadeByAnApp {
            app_name,
            summary: format!("Wrote a note, {title}"),
            about: facts.map(|facts| facts.subject).unwrap_or_default(),
            made_kind: "note",
            made_id: &note_id,
            conversation_id,
        },
        &now,
    )?;
    Ok(format!("Written, as note {note_id}."))
}

fn list_todos(scritto: &Scritto) -> Result<String> {
    let screen = scritto.read_todo_screen(None)?;
    let mut lines = Vec::new();
    for group in &screen.groups {
        for row in &group.rows {
            lines.push(format!("{} · {} · {}", group.title, row.title, row.due_label));
        }
    }
    if lines.is_empty() {
        return Ok("No open to-dos.".to_owned());
    }
    Ok(lines.join("\n"))
}

fn read_note(scritto: &Scritto, note_id: &str) -> Result<String> {
    let text: String = scritto
        .screens()
        .query_row(
            "SELECT text FROM notes WHERE id = ?1 AND deleted_at IS NULL",
            params![note_id],
            |row| row.get(0),
        )
        .context("There is no note with this id.")?;
    Ok(text)
}

fn list_events(scritto: &Scritto, from: &str, until: &str) -> Result<String> {
    let now = scritto.now();
    let day_start = |day: &str| -> Result<i64> {
        let day: Date = day
            .parse()
            .with_context(|| format!("{day} is not a day as YYYY-MM-DD."))?;
        Ok(day_start(day, now.time_zone()))
    };
    let from = day_start(from)?;
    let until = day_start(until)? + 86_400;
    let occurrences = read_occurrences(&scritto.screens(), from, until, &now)?;
    if occurrences.is_empty() {
        return Ok("No events.".to_owned());
    }
    let lines: Vec<String> = occurrences
        .iter()
        .map(|occurrence| {
            let place = if occurrence.location.is_empty() {
                String::new()
            } else {
                format!(" · {}", occurrence.location)
            };
            format!(
                "{} · {}{place}",
                full_time_label(occurrence.starts_at, &now),
                occurrence.title
            )
        })
        .collect();
    Ok(lines.join("\n"))
}
