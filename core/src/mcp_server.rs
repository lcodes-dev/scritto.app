//! A local MCP server (Model Context Protocol, streamable HTTP with plain JSON
//! answers) for AI apps on this computer. It listens on 127.0.0.1 only, needs
//! the key shown in Settings, and offers only the tools the person allowed.
//! Nothing is ever sent from here: an email an AI app writes opens in Scritto
//! for the person to check and send.

use std::sync::Arc;

use anyhow::{Context, Result, bail};
use jiff::civil::Date;
use rusqlite::params;
use serde_json::{Value, json};
use tokio::io::{AsyncBufReadExt, AsyncReadExt, AsyncWriteExt, BufReader};
use tokio::net::{TcpListener, TcpStream};

use crate::calendar::{day_start, read_occurrences};
use crate::settings;
use crate::time_labels::full_time_label;
use crate::{DraftChanges, InboxFilters, NewDraft, NewTodo, Scritto};

pub const MCP_PORT: u16 = 47_823;
const LARGEST_REQUEST: usize = 1_000_000;
const PROTOCOL_VERSION: &str = "2025-06-18";

/// The tools as (name, the switch that allows it, description, input schema).
fn tools() -> Vec<(&'static str, &'static str, &'static str, Value)> {
    vec![
        (
            "search_mail",
            "mcp_read_mail",
            "Searches all mail in Scritto. Returns conversations, newest first, with their ids.",
            json!({ "type": "object", "properties": {
                "query": { "type": "string", "description": "Words to find in senders, subjects and text" },
                "limit": { "type": "integer", "description": "At most this many conversations (20 if left out)" },
            }, "required": ["query"] }),
        ),
        (
            "read_conversation",
            "mcp_read_mail",
            "Reads every email of a conversation, as plain text.",
            json!({ "type": "object", "properties": {
                "conversation_id": { "type": "string" },
            }, "required": ["conversation_id"] }),
        ),
        (
            "write_email",
            "mcp_write_drafts",
            "Writes an email and opens it in Scritto for the person to check and send. It is never sent by this tool.",
            json!({ "type": "object", "properties": {
                "to": { "type": "string", "description": "Addresses, separated by commas" },
                "cc": { "type": "string" },
                "subject": { "type": "string" },
                "body": { "type": "string", "description": "Plain text" },
            }, "required": ["to", "subject", "body"] }),
        ),
        (
            "list_todos",
            "mcp_todos",
            "Lists the open to-dos with when they are due.",
            json!({ "type": "object", "properties": {} }),
        ),
        (
            "add_todo",
            "mcp_todos",
            "Adds a to-do.",
            json!({ "type": "object", "properties": {
                "title": { "type": "string" },
                "due_on": { "type": "string", "description": "A day as YYYY-MM-DD" },
            }, "required": ["title"] }),
        ),
        (
            "list_events",
            "mcp_calendar",
            "Lists the calendar's events from one day to another.",
            json!({ "type": "object", "properties": {
                "from": { "type": "string", "description": "First day, YYYY-MM-DD" },
                "until": { "type": "string", "description": "Last day, YYYY-MM-DD" },
            }, "required": ["from", "until"] }),
        ),
    ]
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
    body: Vec<u8>,
}

async fn answer_connection(scritto: &Scritto, stream: TcpStream) {
    let mut reader = BufReader::new(stream);
    let Ok(request) = read_request(&mut reader).await else {
        return;
    };
    let (status, body) = answer(scritto, &request);
    let content_type = if body.is_empty() {
        ""
    } else {
        "Content-Type: application/json\r\n"
    };
    let head = format!(
        "HTTP/1.1 {status}\r\n{content_type}Content-Length: {}\r\nConnection: close\r\n\r\n",
        body.len()
    );
    let stream = reader.get_mut();
    let _ = stream.write_all(head.as_bytes()).await;
    let _ = stream.write_all(body.as_bytes()).await;
}

async fn read_request(reader: &mut BufReader<TcpStream>) -> Result<Request> {
    let mut request_line = String::new();
    reader.read_line(&mut request_line).await?;
    let mut parts = request_line.split_whitespace();
    let method = parts.next().unwrap_or_default().to_owned();
    let path = parts.next().unwrap_or_default().to_owned();
    let mut authorization = String::new();
    let mut origin = String::new();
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
        body,
    })
}

/// Returns the HTTP status and the JSON body, empty for a notification.
fn answer(scritto: &Scritto, request: &Request) -> (&'static str, String) {
    // A web page in the browser could otherwise reach this server.
    let from_this_computer = request.origin.is_empty()
        || request.origin.starts_with("http://127.0.0.1")
        || request.origin.starts_with("http://localhost");
    if !from_this_computer {
        return ("403 Forbidden", String::new());
    }
    if request.path != "/mcp" {
        return ("404 Not Found", String::new());
    }
    if request.method != "POST" {
        return ("405 Method Not Allowed", String::new());
    }
    let key = settings::read_text(&scritto.screens(), "mcp_key")
        .ok()
        .flatten()
        .unwrap_or_default();
    if key.is_empty() || request.authorization != format!("Bearer {key}") {
        return ("401 Unauthorized", String::new());
    }
    let Ok(message) = serde_json::from_slice::<Value>(&request.body) else {
        return ("400 Bad Request", String::new());
    };
    let Some(id) = message.get("id") else {
        return ("202 Accepted", String::new());
    };
    let method = message["method"].as_str().unwrap_or_default();
    let result = match method {
        "initialize" => json!({
            "protocolVersion": message["params"]["protocolVersion"].as_str().unwrap_or(PROTOCOL_VERSION),
            "capabilities": { "tools": {} },
            "serverInfo": { "name": "Scritto", "version": env!("CARGO_PKG_VERSION") },
            "instructions": "The person's mail, to-dos and calendar in Scritto, as far as they allowed in Settings.",
        }),
        "ping" => json!({}),
        "tools/list" => json!({ "tools": allowed_tools(scritto) }),
        "tools/call" => call_tool(scritto, &message["params"]),
        _ => {
            let error = json!({ "jsonrpc": "2.0", "id": id, "error": { "code": -32601, "message": "Unknown method" } });
            return ("200 OK", error.to_string());
        }
    };
    (
        "200 OK",
        json!({ "jsonrpc": "2.0", "id": id, "result": result }).to_string(),
    )
}

fn allowed_tools(scritto: &Scritto) -> Vec<Value> {
    tools()
        .into_iter()
        .filter(|(_, switch, ..)| settings::is_on(&scritto.screens(), switch).unwrap_or(false))
        .map(|(name, _, description, input_schema)| {
            json!({ "name": name, "description": description, "inputSchema": input_schema })
        })
        .collect()
}

fn call_tool(scritto: &Scritto, params: &Value) -> Value {
    let name = params["name"].as_str().unwrap_or_default();
    let arguments = &params["arguments"];
    let switch = tools()
        .into_iter()
        .find(|(tool, ..)| *tool == name)
        .map(|(_, switch, ..)| switch);
    let outcome = match switch {
        None => Err(anyhow::anyhow!("There is no tool called {name}.")),
        Some(switch) if !settings::is_on(&scritto.screens(), switch).unwrap_or(false) => {
            Err(anyhow::anyhow!("The person switched this off in Scritto's settings."))
        }
        Some(_) => run_tool(scritto, name, arguments),
    };
    let (text, is_error) = match outcome {
        Ok(text) => (text, false),
        Err(problem) => (problem.to_string(), true),
    };
    json!({ "content": [{ "type": "text", "text": text }], "isError": is_error })
}

fn run_tool(scritto: &Scritto, name: &str, arguments: &Value) -> Result<String> {
    let text = |name: &str| arguments[name].as_str().unwrap_or_default().to_owned();
    match name {
        "search_mail" => search_mail(scritto, &text("query"), arguments["limit"].as_u64().unwrap_or(20)),
        "read_conversation" => read_conversation(scritto, &text("conversation_id")),
        "write_email" => write_email(scritto, &text("to"), &text("cc"), &text("subject"), &text("body")),
        "list_todos" => list_todos(scritto),
        "add_todo" => {
            let due_on = Some(text("due_on")).filter(|day| !day.is_empty());
            scritto.add_todo(&NewTodo {
                typed: text("title"),
                list_id: None,
                from_message_id: None,
                due_on,
            })?;
            Ok("Added.".to_owned())
        }
        "list_events" => list_events(scritto, &text("from"), &text("until")),
        _ => bail!("There is no tool called {name}."),
    }
}

fn search_mail(scritto: &Scritto, query: &str, limit: u64) -> Result<String> {
    let filters = InboxFilters {
        search_text: query.to_owned(),
        ..InboxFilters::default()
    };
    let results = scritto.read_inbox_screen(&filters, 0, limit.clamp(1, 100) as u32)?;
    if results.rows.is_empty() {
        return Ok("Nothing found.".to_owned());
    }
    let lines: Vec<String> = results
        .rows
        .iter()
        .map(|row| {
            format!(
                "conversation_id {} · {} · {} · {} · {}",
                row.conversation_id, row.time_label, row.sender_names, row.subject, row.preview
            )
        })
        .collect();
    Ok(lines.join("\n"))
}

fn read_conversation(scritto: &Scritto, conversation_id: &str) -> Result<String> {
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
                row.get::<_, i64>(3)?,
                row.get::<_, String>(4)?,
                row.get::<_, String>(5)?,
            ))
        })?
        .collect::<rusqlite::Result<Vec<_>>>()?;
    if emails.is_empty() {
        bail!("There is no conversation with this id.");
    }
    let now = scritto.now();
    let emails: Vec<String> = emails
        .into_iter()
        .map(|email| with_readable_date(&email, &now))
        .collect();
    Ok(emails.join("\n\n----------\n\n"))
}

/// The date line holds seconds since 1970 until here.
fn with_readable_date(email: &str, now: &jiff::ZonedDateTime) -> String {
    email
        .lines()
        .map(|line| {
            match line
                .strip_prefix("Date: ")
                .and_then(|seconds| seconds.parse::<i64>().ok())
            {
                Some(seconds) => format!("Date: {}", full_time_label(seconds, now)),
                None => line.to_owned(),
            }
        })
        .collect::<Vec<_>>()
        .join("\n")
}

fn write_email(scritto: &Scritto, to: &str, cc: &str, subject: &str, body: &str) -> Result<String> {
    let draft_id = scritto.start_draft(&NewDraft::New)?;
    let draft = scritto
        .read_draft_screen(&draft_id)?
        .context("The email couldn't be started.")?;
    scritto.save_draft(
        &draft_id,
        &DraftChanges {
            sender_address_id: draft.sender_address_id,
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
