use std::sync::Arc;
use std::time::Duration;

use scritto_core::Scritto;
use serde_json::{Value, json};

const ADDRESS: &str = "http://127.0.0.1:47823/mcp";

async fn call(key: &str, method: &str, params: Value) -> reqwest::Response {
    reqwest::Client::new()
        .post(ADDRESS)
        .bearer_auth(key)
        .json(&json!({ "jsonrpc": "2.0", "id": 1, "method": method, "params": params }))
        .send()
        .await
        .unwrap()
}

async fn call_tool(key: &str, name: &str, arguments: Value) -> (String, bool) {
    let answer: Value = call(key, "tools/call", json!({ "name": name, "arguments": arguments }))
        .await
        .json()
        .await
        .unwrap();
    let result = &answer["result"];
    (
        result["content"][0]["text"].as_str().unwrap().to_owned(),
        result["isError"] == true,
    )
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

#[tokio::test(flavor = "multi_thread")]
async fn ai_apps_use_only_what_the_person_allowed_and_never_send() {
    let profile = tempfile::tempdir().unwrap();
    let mut scritto = Scritto::open(profile.path()).unwrap();
    scritto.pretend_the_time_is("2026-12-03T10:15:00[Europe/Rome]".parse().unwrap());
    scritto.add_demo_mailbox(30).unwrap();
    let scritto = Arc::new(scritto);
    scritto.switch_setting("mcp", true).unwrap();
    scritto.switch_setting("mcp_read_mail", true).unwrap();
    scritto.start_syncing().unwrap();
    wait_until_listening().await;
    let key = scritto.read_settings_screen().unwrap().mcp_key;

    assert_eq!(call("wrong key", "tools/list", json!({})).await.status(), 401);

    let tools: Value = call(&key, "tools/list", json!({})).await.json().await.unwrap();
    let tool_names: Vec<&str> = tools["result"]["tools"]
        .as_array()
        .unwrap()
        .iter()
        .map(|tool| tool["name"].as_str().unwrap())
        .collect();
    assert_eq!(tool_names, ["search_mail", "read_conversation"]);

    let (found, _) = call_tool(&key, "search_mail", json!({ "query": "dinner" })).await;
    assert!(found.contains("Dinner on Friday"));

    let email = json!({ "to": "anna@example.com", "subject": "Lunch", "body": "Shall we?" });
    let (refusal, is_error) = call_tool(&key, "write_email", email.clone()).await;
    assert!(is_error);
    assert_eq!(refusal, "The person switched this off in Scritto's settings.");

    scritto.switch_setting("mcp_write_drafts", true).unwrap();
    let (answer, is_error) = call_tool(&key, "write_email", email).await;
    assert!(!is_error, "{answer}");
    let drafts_to_show = scritto.take_drafts_to_show();
    assert_eq!(drafts_to_show.len(), 1);
    let draft = scritto.read_draft_screen(&drafts_to_show[0]).unwrap().unwrap();
    assert_eq!(
        (draft.to.as_str(), draft.subject.as_str()),
        ("anna@example.com", "Lunch")
    );
    assert!(draft.body.starts_with("Shall we?"));

    scritto.switch_setting("mcp", false).unwrap();
    tokio::time::sleep(Duration::from_millis(300)).await;
    assert!(reqwest::Client::new().post(ADDRESS).send().await.is_err());
}
