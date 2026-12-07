use scritto_core::{Scritto, make_licence_code};
use serde_json::{Value, json};
use std::sync::Arc;
use std::time::Duration;
use tokio::io::{AsyncBufReadExt, AsyncReadExt, AsyncWriteExt, BufReader};
use tokio::net::TcpListener;

const TEST_SEED: [u8; 32] = [7; 32];
const SOLD_KEY: &str = "SCRT-4F2K-9QX1";

/// Answers as Scritto's activation server: a code for the key Creem sold, a problem for any other.
async fn start_activation_server() -> String {
    let listener = TcpListener::bind("127.0.0.1:0").await.unwrap();
    let address = format!("http://127.0.0.1:{}/activate", listener.local_addr().unwrap().port());
    tokio::spawn(async move {
        while let Ok((stream, _)) = listener.accept().await {
            let mut reader = BufReader::new(stream);
            let mut length = 0;
            loop {
                let mut line = String::new();
                reader.read_line(&mut line).await.unwrap();
                if line.trim().is_empty() {
                    break;
                }
                if let Some(value) = line.to_ascii_lowercase().strip_prefix("content-length:") {
                    length = value.trim().parse().unwrap();
                }
            }
            let mut body = vec![0; length];
            reader.read_exact(&mut body).await.unwrap();
            let request: Value = serde_json::from_slice(&body).unwrap();
            let is_sold_key = request["key"] == SOLD_KEY && !request["instance_name"].as_str().unwrap().is_empty();
            let (status, answer) = if is_sold_key {
                (
                    "200 OK",
                    json!({ "code": make_licence_code(&TEST_SEED, SOLD_KEY).unwrap() }),
                )
            } else {
                ("404 Not Found", json!({ "message": "This licence key doesn't exist." }))
            };
            let answer = answer.to_string();
            let response = format!(
                "HTTP/1.1 {status}\r\nContent-Type: application/json\r\nContent-Length: {}\r\nConnection: close\r\n\r\n{answer}",
                answer.len()
            );
            reader.get_mut().write_all(response.as_bytes()).await.unwrap();
        }
    });
    address
}

#[tokio::test]
async fn a_licence_key_bought_on_creem_is_activated_once_and_then_checked_offline() {
    let profile = tempfile::tempdir().unwrap();
    let mut scritto = Scritto::open(profile.path()).unwrap();
    scritto.activate_licences_with(&start_activation_server().await);

    let problem = scritto.enter_licence("WRONG-KEY").await.unwrap_err();
    assert_eq!(problem.to_string(), "This licence key doesn't exist.");
    assert!(!scritto.read_licence_screen().unwrap().is_licensed);

    scritto.enter_licence(&format!("  {SOLD_KEY}\n")).await.unwrap();
    let screen = scritto.read_licence_screen().unwrap();
    assert!(screen.is_licensed);
    assert_eq!(screen.licensed_to, SOLD_KEY);
}

#[tokio::test]
async fn a_licence_code_works_without_the_activation_server() {
    let profile = tempfile::tempdir().unwrap();
    let mut scritto = Scritto::open(profile.path()).unwrap();
    scritto.activate_licences_with("http://127.0.0.1:9/nobody-listens");
    let code = make_licence_code(&TEST_SEED, "anna@example.com").unwrap();
    scritto.enter_licence(&code).await.unwrap();
    assert_eq!(scritto.read_licence_screen().unwrap().licensed_to, "anna@example.com");
}

#[tokio::test]
async fn the_bundle_model_starts_downloading_as_soon_as_scritto_is_licensed() {
    let profile = tempfile::tempdir().unwrap();
    let model_server = TcpListener::bind("127.0.0.1:0").await.unwrap();
    let mut scritto = Scritto::open(profile.path()).unwrap();
    scritto.use_the_bundle_model_from(&format!(
        "http://127.0.0.1:{}",
        model_server.local_addr().unwrap().port()
    ));
    let scritto = Arc::new(scritto);
    scritto.start_syncing().unwrap();

    let early_request = tokio::time::timeout(Duration::from_millis(500), model_server.accept()).await;
    assert!(early_request.is_err(), "nothing is downloaded before the licence");

    let code = make_licence_code(&TEST_SEED, "anna@example.com").unwrap();
    scritto.enter_licence(&code).await.unwrap();
    let request = tokio::time::timeout(Duration::from_secs(5), model_server.accept()).await;
    assert!(request.is_ok(), "the download starts right after the licence");
}
