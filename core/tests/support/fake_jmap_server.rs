//! A small JMAP server for tests, with Inbox, Sent, Trash, Archive and a
//! Receipts mailbox that has no role. It answers one request per connection.

use std::sync::{Arc, Mutex};

use serde_json::{Value, json};
use tokio::io::{AsyncBufReadExt, AsyncReadExt, AsyncWriteExt, BufReader};
use tokio::net::{TcpListener, TcpStream};

pub const TOKEN: &str = "fmu1-test-token";

const MAILBOXES: [(&str, &str); 5] = [
    ("inbox", "Inbox"),
    ("sent", "Sent"),
    ("trash", "Trash"),
    ("archive", "Archive"),
    ("receipts", "Receipts"),
];

struct StoredEmail {
    id: String,
    raw: String,
    message_id: String,
    mailbox_ids: Vec<String>,
    is_read: bool,
}

pub struct Submission {
    pub recipients: Vec<String>,
    pub raw: String,
}

#[derive(Default)]
struct Mail {
    emails: Vec<StoredEmail>,
    /// Every change as (state after it, email id, "created", "updated" or "destroyed").
    changes: Vec<(u32, String, &'static str)>,
    uploads: Vec<String>,
    submissions: Vec<Submission>,
}

impl Mail {
    fn state(&self) -> u32 {
        self.changes.len() as u32
    }

    fn record(&mut self, email_id: &str, kind: &'static str) {
        let state = self.state() + 1;
        self.changes.push((state, email_id.to_owned(), kind));
    }

    fn email(&mut self, email_id: &str) -> Option<&mut StoredEmail> {
        self.emails.iter_mut().find(|email| email.id == email_id)
    }
}

#[derive(Clone)]
pub struct FakeJmapServer {
    pub session_address: String,
    mail: Arc<Mutex<Mail>>,
}

struct Request {
    method: String,
    path: String,
    authorization: String,
    body: String,
}

impl FakeJmapServer {
    pub async fn start() -> FakeJmapServer {
        let listener = TcpListener::bind("127.0.0.1:0").await.unwrap();
        let server = FakeJmapServer {
            session_address: format!("http://127.0.0.1:{}/session", listener.local_addr().unwrap().port()),
            mail: Arc::default(),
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

    pub fn deliver(&self, mailbox: &str, message_id: &str, subject: &str) {
        let raw = format!(
            "From: Anna Ferri <anna@example.com>\r\nTo: me@example.com\r\nSubject: {subject}\r\n\
             Date: Thu, 03 Dec 2026 09:00:00 +0000\r\nMessage-ID: <{message_id}>\r\n\r\nHello!\r\n"
        );
        self.store(raw, mailbox, false);
    }

    fn store(&self, raw: String, mailbox: &str, is_read: bool) -> String {
        let message_id = raw
            .split_once("Message-ID: <")
            .and_then(|(_, rest)| rest.split_once('>'))
            .map(|(message_id, _)| message_id.to_owned())
            .unwrap_or_default();
        let mut mail = self.mail.lock().unwrap();
        let id = format!("email-{}", mail.emails.len() + 1);
        mail.emails.push(StoredEmail {
            id: id.clone(),
            raw,
            message_id,
            mailbox_ids: vec![mailbox.to_owned()],
            is_read,
        });
        mail.record(&id, "created");
        id
    }

    /// Moves the email as another app would.
    pub fn move_email(&self, message_id: &str, mailbox: &str) {
        let mut mail = self.mail.lock().unwrap();
        let id = mail
            .emails
            .iter()
            .find(|email| email.message_id == message_id)
            .unwrap()
            .id
            .clone();
        mail.email(&id).unwrap().mailbox_ids = vec![mailbox.to_owned()];
        mail.record(&id, "updated");
    }

    /// Reads the email as another app would.
    pub fn read_email(&self, message_id: &str) {
        let mut mail = self.mail.lock().unwrap();
        let id = mail
            .emails
            .iter()
            .find(|email| email.message_id == message_id)
            .unwrap()
            .id
            .clone();
        mail.email(&id).unwrap().is_read = true;
        mail.record(&id, "updated");
    }

    pub fn delete_email(&self, message_id: &str) {
        let mut mail = self.mail.lock().unwrap();
        let id = mail
            .emails
            .iter()
            .find(|email| email.message_id == message_id)
            .unwrap()
            .id
            .clone();
        mail.emails.retain(|email| email.id != id);
        mail.record(&id, "destroyed");
    }

    pub fn mailboxes_of(&self, message_id: &str) -> Vec<String> {
        let mail = self.mail.lock().unwrap();
        let email = mail.emails.iter().find(|email| email.message_id == message_id).unwrap();
        email.mailbox_ids.clone()
    }

    pub fn is_read(&self, message_id: &str) -> bool {
        let mail = self.mail.lock().unwrap();
        mail.emails
            .iter()
            .find(|email| email.message_id == message_id)
            .unwrap()
            .is_read
    }

    /// The raw text of every email in a mailbox.
    pub fn emails_in(&self, mailbox: &str) -> Vec<String> {
        let mail = self.mail.lock().unwrap();
        mail.emails
            .iter()
            .filter(|email| email.mailbox_ids.iter().any(|id| id == mailbox))
            .map(|email| email.raw.clone())
            .collect()
    }

    pub fn submissions(&self) -> Vec<(Vec<String>, String)> {
        let mail = self.mail.lock().unwrap();
        mail.submissions
            .iter()
            .map(|submission| (submission.recipients.clone(), submission.raw.clone()))
            .collect()
    }

    async fn serve(self, stream: TcpStream) {
        let mut reader = BufReader::new(stream);
        let Some(request) = read_request(&mut reader).await else {
            return;
        };
        let (status, body) = if request.authorization != format!("Bearer {TOKEN}") {
            ("401 Unauthorized", String::new())
        } else {
            ("200 OK", self.answer(&request))
        };
        let response = format!(
            "HTTP/1.1 {status}\r\nContent-Type: application/json\r\nContent-Length: {}\r\n\
             Connection: close\r\n\r\n{body}",
            body.len()
        );
        let _ = reader.get_mut().write_all(response.as_bytes()).await;
    }

    fn answer(&self, request: &Request) -> String {
        let base = self.session_address.trim_end_matches("/session");
        match (request.method.as_str(), request.path.as_str()) {
            ("GET", "/session") => json!({
                "apiUrl": format!("{base}/api"),
                "downloadUrl": format!("{base}/download/{{accountId}}/{{blobId}}/{{name}}?type={{type}}"),
                "uploadUrl": format!("{base}/upload/{{accountId}}/"),
                "primaryAccounts": { "urn:ietf:params:jmap:mail": "account-1" },
            })
            .to_string(),
            ("POST", "/api") => {
                let request: Value = serde_json::from_str(&request.body).unwrap();
                let call = &request["methodCalls"][0];
                let method = call[0].as_str().unwrap();
                let answer = self.answer_method(method, &call[1]);
                json!({ "methodResponses": [[method, answer, "0"]] }).to_string()
            }
            ("POST", path) if path.starts_with("/upload/") => {
                let mut mail = self.mail.lock().unwrap();
                mail.uploads.push(request.body.clone());
                json!({ "blobId": format!("upload-{}", mail.uploads.len() - 1) }).to_string()
            }
            ("GET", path) if path.starts_with("/download/") => {
                let blob_id = path.split('/').nth(3).unwrap();
                let email_id = blob_id.trim_start_matches("blob-");
                let mail = self.mail.lock().unwrap();
                let email = mail.emails.iter().find(|email| email.id == email_id).unwrap();
                email.raw.clone()
            }
            _ => String::new(),
        }
    }

    fn answer_method(&self, method: &str, arguments: &Value) -> Value {
        match method {
            "Mailbox/get" => {
                let list: Vec<Value> = MAILBOXES
                    .iter()
                    .map(|(id, name)| {
                        let role = if *id == "receipts" { Value::Null } else { json!(id) };
                        json!({ "id": id, "name": name, "role": role })
                    })
                    .collect();
                json!({ "list": list })
            }
            "Email/get" => {
                let mail = self.mail.lock().unwrap();
                let list: Vec<Value> = arguments["ids"]
                    .as_array()
                    .unwrap()
                    .iter()
                    .filter_map(|id| mail.emails.iter().find(|email| email.id == id.as_str().unwrap()))
                    .map(|email| {
                        let mailbox_ids: serde_json::Map<String, Value> =
                            email.mailbox_ids.iter().map(|id| (id.clone(), json!(true))).collect();
                        let keywords = if email.is_read {
                            json!({ "$seen": true })
                        } else {
                            json!({})
                        };
                        json!({
                            "id": email.id,
                            "blobId": format!("blob-{}", email.id),
                            "mailboxIds": mailbox_ids,
                            "keywords": keywords,
                            "messageId": [email.message_id],
                        })
                    })
                    .collect();
                json!({ "list": list, "state": mail.state().to_string() })
            }
            "Email/query" => {
                let mail = self.mail.lock().unwrap();
                let filter = &arguments["filter"];
                let ids: Vec<&str> = mail
                    .emails
                    .iter()
                    .rev()
                    .filter(|email| match filter["header"].as_array() {
                        Some(header) => header[1].as_str().unwrap() == format!("<{}>", email.message_id),
                        None => {
                            let mailboxes: Vec<&str> = filter["conditions"]
                                .as_array()
                                .unwrap()
                                .iter()
                                .map(|condition| condition["inMailbox"].as_str().unwrap())
                                .collect();
                            email.mailbox_ids.iter().any(|id| mailboxes.contains(&id.as_str()))
                        }
                    })
                    .map(|email| email.id.as_str())
                    .collect();
                let position = arguments["position"].as_u64().unwrap_or(0) as usize;
                let limit = arguments["limit"].as_u64().unwrap_or(1000) as usize;
                let page: Vec<&str> = ids.into_iter().skip(position).take(limit).collect();
                json!({ "ids": page })
            }
            "Email/changes" => {
                let mail = self.mail.lock().unwrap();
                let since: u32 = arguments["sinceState"].as_str().unwrap().parse().unwrap();
                let of_kind = |kind: &str| -> Vec<String> {
                    let mut ids: Vec<String> = mail
                        .changes
                        .iter()
                        .filter(|(state, _, change)| *state > since && *change == kind)
                        .map(|(_, id, _)| id.clone())
                        .collect();
                    ids.dedup();
                    ids
                };
                json!({
                    "created": of_kind("created"),
                    "updated": of_kind("updated"),
                    "destroyed": of_kind("destroyed"),
                    "newState": mail.state().to_string(),
                    "hasMoreChanges": false,
                })
            }
            "Email/set" => {
                let mut mail = self.mail.lock().unwrap();
                for (id, update) in arguments["update"].as_object().into_iter().flatten() {
                    let email = mail.email(id).unwrap();
                    if let Some(seen) = update.get("keywords/$seen") {
                        email.is_read = *seen == true;
                    }
                    if let Some(mailbox_ids) = update["mailboxIds"].as_object() {
                        email.mailbox_ids = mailbox_ids.keys().cloned().collect();
                    }
                    mail.record(id, "updated");
                }
                for id in arguments["destroy"].as_array().into_iter().flatten() {
                    let id = id.as_str().unwrap();
                    mail.emails.retain(|email| email.id != id);
                    mail.record(id, "destroyed");
                }
                json!({})
            }
            "Email/import" => {
                let import = &arguments["emails"]["sent"];
                let upload_number: usize = import["blobId"]
                    .as_str()
                    .unwrap()
                    .trim_start_matches("upload-")
                    .parse()
                    .unwrap();
                let raw = self.mail.lock().unwrap().uploads[upload_number].clone();
                let mailbox = import["mailboxIds"].as_object().unwrap().keys().next().unwrap().clone();
                let id = self.store(raw, &mailbox, true);
                json!({ "created": { "sent": { "id": id } } })
            }
            "Identity/get" => json!({ "list": [{ "id": "identity-1", "email": "me@example.com" }] }),
            "EmailSubmission/set" => {
                let mut mail = self.mail.lock().unwrap();
                let submission = &arguments["create"]["send"];
                let email_id = submission["emailId"].as_str().unwrap();
                let raw = mail.email(email_id).unwrap().raw.clone();
                let recipients = submission["envelope"]["rcptTo"]
                    .as_array()
                    .unwrap()
                    .iter()
                    .map(|recipient| recipient["email"].as_str().unwrap().to_owned())
                    .collect();
                mail.submissions.push(Submission { recipients, raw });
                json!({ "created": { "send": { "id": "submission-1" } } })
            }
            _ => json!({}),
        }
    }
}

async fn read_request(reader: &mut BufReader<TcpStream>) -> Option<Request> {
    let mut request_line = String::new();
    reader.read_line(&mut request_line).await.ok()?;
    let mut parts = request_line.split_whitespace();
    let method = parts.next()?.to_owned();
    let path = parts.next()?.to_owned();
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
            match name.trim().to_lowercase().as_str() {
                "authorization" => authorization = value.trim().to_owned(),
                "content-length" => length = value.trim().parse().unwrap_or(0),
                _ => {}
            }
        }
    }
    let mut body = vec![0; length];
    reader.read_exact(&mut body).await.ok()?;
    Some(Request {
        method,
        path,
        authorization,
        body: String::from_utf8_lossy(&body).into_owned(),
    })
}
