use std::io::{BufRead, BufReader, Lines, Write};
use std::path::Path;
use std::process::{Child, ChildStdin, ChildStdout, Command, Stdio};
use std::sync::Arc;
use std::time::Duration;

use scritto_core::{AiPermission, Scritto};
use serde_json::{Value, json};

const ADDRESS: &str = "http://127.0.0.1:47823/mcp";

/// `scritto-mcp` as Claude Code runs it, finding the key in `home`.
struct Bridge {
    process: Child,
    input: ChildStdin,
    output: Lines<BufReader<ChildStdout>>,
    next_id: u32,
}

impl Bridge {
    fn start(home: &Path) -> Bridge {
        let mut process = Command::new(env!("CARGO_BIN_EXE_scritto-mcp"))
            .env("HOME", home)
            .env("XDG_CONFIG_HOME", home.join(".config"))
            .stdin(Stdio::piped())
            .stdout(Stdio::piped())
            .spawn()
            .unwrap();
        let input = process.stdin.take().unwrap();
        let output = BufReader::new(process.stdout.take().unwrap()).lines();
        Bridge {
            process,
            input,
            output,
            next_id: 1,
        }
    }

    fn ask(&mut self, method: &str, params: Value) -> Value {
        self.next_id += 1;
        let request = json!({ "jsonrpc": "2.0", "id": self.next_id, "method": method, "params": params });
        writeln!(self.input, "{request}").unwrap();
        serde_json::from_str(&self.output.next().unwrap().unwrap()).unwrap()
    }

    fn tool_names(&mut self) -> Vec<String> {
        self.ask("tools/list", json!({}))["result"]["tools"]
            .as_array()
            .unwrap()
            .iter()
            .map(|tool| tool["name"].as_str().unwrap().to_owned())
            .collect()
    }

    fn call_tool(&mut self, name: &str, arguments: Value) -> (String, bool) {
        let answer = self.ask("tools/call", json!({ "name": name, "arguments": arguments }));
        let result = &answer["result"];
        (
            result["content"][0]["text"].as_str().unwrap().to_owned(),
            result["isError"] == true,
        )
    }
}

impl Drop for Bridge {
    fn drop(&mut self) {
        let _ = self.process.kill();
    }
}

async fn wait_until_listening() {
    for _ in 0..50 {
        if reqwest::Client::new().post(ADDRESS).send().await.is_ok() {
            return;
        }
        tokio::time::sleep(Duration::from_millis(100)).await;
    }
    panic!("the MCP server never started");
}

fn every_account_allows(scritto: &Scritto, permission: AiPermission) {
    every_account_sets(scritto, permission, true);
}

fn every_account_sets(scritto: &Scritto, permission: AiPermission, is_allowed: bool) {
    let screen = scritto.read_claude_code_and_codex_screen().unwrap();
    scritto
        .set_ai_permission(&screen.accounts[0].account_id, permission, is_allowed)
        .unwrap();
}

#[tokio::test(flavor = "multi_thread")]
async fn claude_code_does_only_what_each_account_allows_and_never_sends() {
    let home = tempfile::tempdir().unwrap();
    let mut scritto = Scritto::open(&home.path().join("profile")).unwrap();
    scritto.pretend_the_time_is("2026-12-03T10:15:00[Europe/Rome]".parse().unwrap());
    scritto.keep_mcp_key_file_at(key_file(home.path()));
    scritto.add_demo_mailbox(30).unwrap();
    let scritto = Arc::new(scritto);
    scritto.switch_setting("mcp", true).unwrap();
    scritto.set_same_ai_permissions_for_every_account(true).unwrap();
    scritto.start_syncing().unwrap();
    wait_until_listening().await;

    let wrong_key = reqwest::Client::new()
        .post(ADDRESS)
        .bearer_auth("wrong key")
        .send()
        .await
        .unwrap();
    assert_eq!(wrong_key.status(), 401);

    let mut claude_code = Bridge::start(home.path());
    let initialize = json!({ "protocolVersion": "2025-06-18", "clientInfo": { "name": "claude-code" } });
    assert_eq!(
        claude_code.ask("initialize", initialize)["result"]["serverInfo"]["name"],
        "Scritto"
    );
    // Reading and drafting are allowed until the person says otherwise.
    assert_eq!(
        claude_code.tool_names(),
        ["search_mail", "read_conversation", "write_reply", "write_email"]
    );
    every_account_sets(&scritto, AiPermission::Read, false);
    every_account_sets(&scritto, AiPermission::Draft, false);
    assert!(claude_code.tool_names().is_empty());

    every_account_allows(&scritto, AiPermission::Read);
    assert_eq!(claude_code.tool_names(), ["search_mail", "read_conversation"]);
    let (found, _) = claude_code.call_tool("search_mail", json!({ "query": "dinner" }));
    assert!(found.contains("Dinner on Friday"), "{found}");
    let conversation_id = found
        .lines()
        .next()
        .unwrap()
        .strip_prefix("conversation_id ")
        .unwrap()
        .split(' ')
        .next()
        .unwrap()
        .to_owned();

    let reply = json!({ "conversation_id": conversation_id, "text": "Count me in!" });
    let (refusal, is_error) = claude_code.call_tool("write_reply", reply.clone());
    assert!(is_error);
    assert_eq!(refusal, "The person switched this off in Scritto.");

    every_account_allows(&scritto, AiPermission::Draft);
    let (answer, is_error) = claude_code.call_tool("write_reply", reply);
    assert!(!is_error, "{answer}");
    let conversation = scritto
        .read_conversation_screen(&conversation_id, None)
        .unwrap()
        .unwrap();
    let suggested_reply = conversation.suggested_reply.unwrap();
    assert_eq!(
        (suggested_reply.text.as_str(), suggested_reply.suggested_by.as_str()),
        ("Count me in!", "Claude Code")
    );

    let screen = scritto.read_claude_code_and_codex_screen().unwrap();
    assert!(screen.apps[0].detail.starts_with("Last used 10:15 · 1 action today"));
    assert_eq!(screen.apps[1].detail, "Not set up yet");
    let drafted = &screen.activity[0].rows[0];
    assert!(drafted.summary.starts_with("Drafted a reply to "));
    assert!(
        drafted.detail.starts_with("Claude Code · 10:15 · Dinner"),
        "{}",
        drafted.detail
    );

    scritto.undo_ai_activity(&drafted.activity_id).unwrap();
    let conversation = scritto
        .read_conversation_screen(&conversation_id, None)
        .unwrap()
        .unwrap();
    assert_eq!(conversation.suggested_reply, None);
    let screen = scritto.read_claude_code_and_codex_screen().unwrap();
    assert!(screen.activity[0].rows[0].is_undone);

    scritto.switch_setting("ai_read_plans", true).unwrap();
    assert!(claude_code.tool_names().contains(&"list_todos".to_owned()));

    scritto.disconnect_ai_apps().unwrap();
    tokio::time::sleep(Duration::from_millis(300)).await;
    assert!(reqwest::Client::new().post(ADDRESS).send().await.is_err());
    assert!(!key_file(home.path()).exists());
    let refused = claude_code.ask("tools/list", json!({}));
    assert!(
        refused["error"]["message"]
            .as_str()
            .unwrap()
            .starts_with("Scritto isn't open")
    );
    assert!(scritto.read_claude_code_and_codex_screen().unwrap().apps[0].detail == "Not set up yet");
}

/// Where `scritto-mcp` looks for the key with this home folder.
fn key_file(home: &Path) -> std::path::PathBuf {
    if cfg!(target_os = "macos") {
        home.join("Library/Application Support/Scritto/mcp.json")
    } else {
        home.join(".config/scritto/mcp.json")
    }
}
