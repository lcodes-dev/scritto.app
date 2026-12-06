//! `scritto-mcp`: lets Claude Code and Codex reach Scritto. They talk MCP over
//! this program's stdin and stdout, one JSON-RPC message per line; each message
//! goes on to Scritto's local MCP server with the key Scritto keeps for it.

use std::io::{BufRead, BufReader, Read, Write};
use std::net::TcpStream;

use anyhow::{Context, Result};
use serde_json::{Value, json};

const NOT_REACHABLE: &str = "Scritto isn't open, or Claude Code and Codex are switched off in Scritto's Connections.";

fn main() {
    let mut session_id = String::new();
    let mut output = std::io::stdout().lock();
    for line in std::io::stdin().lock().lines() {
        let Ok(line) = line else {
            break;
        };
        if line.trim().is_empty() {
            continue;
        }
        let answer = match pass_on(&line, &mut session_id) {
            Ok(answer) => answer,
            Err(_) => error_for(&line),
        };
        if !answer.is_empty() {
            let _ = writeln!(output, "{answer}");
            let _ = output.flush();
        }
    }
}

/// Scritto's answer, empty for a notification.
fn pass_on(message: &str, session_id: &mut String) -> Result<String> {
    let key_file = scritto_core::mcp_key_file_location().context("no home folder")?;
    let server: Value = serde_json::from_slice(&std::fs::read(key_file)?)?;
    let port = server["port"].as_u64().context("no port")?;
    let key = server["key"].as_str().context("no key")?;
    let mut stream = TcpStream::connect(("127.0.0.1", port as u16))?;
    let mut head = format!(
        "POST /mcp HTTP/1.1\r\nHost: 127.0.0.1\r\nAuthorization: Bearer {key}\r\n\
         Content-Type: application/json\r\nContent-Length: {}\r\n",
        message.len()
    );
    if !session_id.is_empty() {
        head.push_str(&format!("Mcp-Session-Id: {session_id}\r\n"));
    }
    head.push_str("Connection: close\r\n\r\n");
    stream.write_all(head.as_bytes())?;
    stream.write_all(message.as_bytes())?;

    let mut reader = BufReader::new(stream);
    let mut status_line = String::new();
    reader.read_line(&mut status_line)?;
    loop {
        let mut line = String::new();
        reader.read_line(&mut line)?;
        let line = line.trim_end();
        if line.is_empty() {
            break;
        }
        if let Some((name, value)) = line.split_once(':')
            && name.eq_ignore_ascii_case("mcp-session-id")
        {
            *session_id = value.trim().to_owned();
        }
    }
    let mut body = String::new();
    reader.read_to_string(&mut body)?;
    if !status_line.contains(" 200 ") && !status_line.contains(" 202 ") {
        anyhow::bail!("Scritto answered {status_line}");
    }
    Ok(body.trim().to_owned())
}

/// A request gets an error it can show; a notification gets nothing.
fn error_for(message: &str) -> String {
    let id = serde_json::from_str::<Value>(message)
        .ok()
        .and_then(|message| message.get("id").cloned());
    match id {
        Some(id) => json!({
            "jsonrpc": "2.0",
            "id": id,
            "error": { "code": -32000, "message": NOT_REACHABLE },
        })
        .to_string(),
        None => String::new(),
    }
}
