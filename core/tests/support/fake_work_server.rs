//! A small server for tests that answers as GitHub, Jira, Linear and Todoist
//! answer the requests for the person's open work. It answers one request per
//! connection, and only with the right token.

use std::sync::{Arc, Mutex};

use base64::Engine;
use base64::engine::general_purpose::STANDARD as BASE64;
use serde_json::{Value, json};
use tokio::io::{AsyncBufReadExt, AsyncReadExt, AsyncWriteExt, BufReader};
use tokio::net::{TcpListener, TcpStream};

pub const TOKEN: &str = "work-token";
pub const JIRA_USER: &str = "me@studio.example";

/// An open item: (id, title, due day).
pub type OpenItem = (&'static str, &'static str, Option<&'static str>);

#[derive(Clone)]
pub struct FakeWorkServer {
    pub address: String,
    open_items: Arc<Mutex<Vec<OpenItem>>>,
}

impl FakeWorkServer {
    pub async fn start(open_items: Vec<OpenItem>) -> FakeWorkServer {
        let listener = TcpListener::bind("127.0.0.1:0").await.unwrap();
        let server = FakeWorkServer {
            address: format!("http://127.0.0.1:{}", listener.local_addr().unwrap().port()),
            open_items: Arc::new(Mutex::new(open_items)),
        };
        let accepting = server.clone();
        tokio::spawn(async move {
            while let Ok((stream, _)) = listener.accept().await {
                let connection = accepting.clone();
                tokio::spawn(async move { connection.serve(stream).await });
            }
        });
        server
    }

    /// The item is closed or done in the service.
    pub fn close(&self, id: &str) {
        self.open_items.lock().unwrap().retain(|(item_id, ..)| *item_id != id);
    }

    async fn serve(self, stream: TcpStream) {
        let mut reader = BufReader::new(stream);
        let Some((path, authorization)) = read_request(&mut reader).await else {
            return;
        };
        let (status, body) = match self.answer(&path, &authorization) {
            Some(body) => ("200 OK", body.to_string()),
            None => ("401 Unauthorized", String::new()),
        };
        let response = format!(
            "HTTP/1.1 {status}\r\nContent-Type: application/json\r\nContent-Length: {}\r\nConnection: close\r\n\r\n{body}",
            body.len()
        );
        let _ = reader.get_mut().write_all(response.as_bytes()).await;
    }

    fn answer(&self, path: &str, authorization: &str) -> Option<Value> {
        let items = self.open_items.lock().unwrap().clone();
        let jira_authorization = format!("Basic {}", BASE64.encode(format!("{JIRA_USER}:{TOKEN}")));
        if path.starts_with("/search/issues") && authorization == format!("Bearer {TOKEN}") {
            let is_review_search = path.contains("review-requested");
            let items: Vec<Value> = items
                .iter()
                .filter(|(id, ..)| id.starts_with("review") == is_review_search)
                .enumerate()
                .map(|(index, (id, title, due_on))| {
                    json!({
                        "id": id, "number": 230 + index, "title": title,
                        "html_url": format!("https://github.com/studio/kiko-shop/issues/{id}"),
                        "repository_url": "https://api.github.com/repos/studio/kiko-shop",
                        "milestone": due_on.map(|day| json!({ "due_on": format!("{day}T08:00:00Z") })),
                    })
                })
                .collect();
            Some(json!({ "items": items }))
        } else if path.starts_with("/rest/api/3/search/jql") && authorization == jira_authorization {
            let issues: Vec<Value> = items
                .iter()
                .map(|(id, title, due_on)| json!({ "id": id, "key": format!("KIKO-{id}"), "fields": { "summary": title, "duedate": due_on } }))
                .collect();
            Some(json!({ "issues": issues }))
        } else if path.starts_with("/graphql") && authorization == TOKEN {
            let nodes: Vec<Value> = items
                .iter()
                .map(|(id, title, due_on)| {
                    json!({ "id": id, "identifier": format!("ENG-{id}"), "title": title,
                            "url": format!("https://linear.app/studio/issue/ENG-{id}"), "dueDate": due_on })
                })
                .collect();
            Some(json!({ "data": { "viewer": { "assignedIssues": { "nodes": nodes } } } }))
        } else if path.starts_with("/api/v1/tasks") && authorization == format!("Bearer {TOKEN}") {
            let tasks: Vec<Value> = items
                .iter()
                .map(|(id, title, due_on)| json!({ "id": id, "content": title, "due": due_on.map(|day| json!({ "date": day })) }))
                .collect();
            Some(json!({ "results": tasks, "next_cursor": null }))
        } else {
            None
        }
    }
}

/// The request's path and its Authorization header.
async fn read_request(reader: &mut BufReader<TcpStream>) -> Option<(String, String)> {
    let mut request_line = String::new();
    reader.read_line(&mut request_line).await.ok()?;
    let path = request_line.split_whitespace().nth(1)?.to_owned();
    let mut authorization = String::new();
    let mut length = 0;
    loop {
        let mut line = String::new();
        reader.read_line(&mut line).await.ok()?;
        let line = line.trim_end();
        if line.is_empty() {
            break;
        }
        if let Some((name, value)) = line.split_once(':') {
            if name.eq_ignore_ascii_case("authorization") {
                authorization = value.trim().to_owned();
            } else if name.eq_ignore_ascii_case("content-length") {
                length = value.trim().parse().unwrap_or(0);
            }
        }
    }
    let mut body = vec![0; length];
    reader.read_exact(&mut body).await.ok()?;
    Some((path, authorization))
}
