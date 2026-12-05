//! A small CalDAV server for tests, with a Work calendar and a read-only
//! Holidays calendar. It answers one request per connection.

use std::collections::BTreeMap;
use std::sync::{Arc, Mutex};

use base64::Engine;
use base64::engine::general_purpose::STANDARD as BASE64;
use tokio::io::{AsyncBufReadExt, AsyncReadExt, AsyncWriteExt, BufReader};
use tokio::net::{TcpListener, TcpStream};

use super::fake_mail_server::PASSWORD;

pub const USER_NAME: &str = "me@example.com";

#[derive(Default)]
struct Calendars {
    /// Goes up with every change, as the calendars' version.
    version: u32,
    /// Event address to (etag, iCalendar text).
    events: BTreeMap<String, (String, String)>,
}

#[derive(Clone)]
pub struct FakeCalendarServer {
    pub address: String,
    calendars: Arc<Mutex<Calendars>>,
}

struct Request {
    method: String,
    path: String,
    headers: Vec<(String, String)>,
    body: String,
}

impl FakeCalendarServer {
    pub async fn start() -> FakeCalendarServer {
        let listener = TcpListener::bind("127.0.0.1:0").await.unwrap();
        let server = FakeCalendarServer {
            address: format!("http://127.0.0.1:{}/", listener.local_addr().unwrap().port()),
            calendars: Arc::default(),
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

    /// Adds or changes an event as another app would.
    pub fn put_event(&self, path: &str, ical_text: &str) {
        let mut calendars = self.calendars.lock().unwrap();
        calendars.version += 1;
        let etag = format!("\"{}\"", calendars.version);
        calendars.events.insert(path.to_owned(), (etag, ical_text.to_owned()));
    }

    pub fn remove_event(&self, path: &str) {
        let mut calendars = self.calendars.lock().unwrap();
        calendars.version += 1;
        calendars.events.remove(path);
    }

    pub fn event_text(&self, path: &str) -> Option<String> {
        let calendars = self.calendars.lock().unwrap();
        calendars.events.get(path).map(|(_, text)| text.clone())
    }

    pub fn event_paths(&self) -> Vec<String> {
        self.calendars.lock().unwrap().events.keys().cloned().collect()
    }

    async fn serve(self, stream: TcpStream) {
        let mut reader = BufReader::new(stream);
        let Some(request) = read_request(&mut reader).await else {
            return;
        };
        let (status, extra_headers, body) = self.answer(&request);
        let response = format!(
            "HTTP/1.1 {status}\r\n{extra_headers}Content-Type: application/xml; charset=utf-8\r\n\
             Content-Length: {}\r\nConnection: close\r\n\r\n{body}",
            body.len()
        );
        let _ = reader.get_mut().write_all(response.as_bytes()).await;
    }

    fn answer(&self, request: &Request) -> (&'static str, String, String) {
        let expected = format!("Basic {}", BASE64.encode(format!("{USER_NAME}:{PASSWORD}")));
        if request.header("authorization") != Some(expected.as_str()) {
            return ("401 Unauthorized", String::new(), String::new());
        }
        let mut calendars = self.calendars.lock().unwrap();
        match (request.method.as_str(), request.path.as_str()) {
            ("PROPFIND", "/" | "/.well-known/caldav") => (
                "207 Multi-Status",
                String::new(),
                multistatus(&[(
                    "/",
                    "<d:current-user-principal><d:href>/principals/me/</d:href></d:current-user-principal>",
                )]),
            ),
            ("PROPFIND", "/principals/me/") => (
                "207 Multi-Status",
                String::new(),
                multistatus(&[(
                    "/principals/me/",
                    "<c:calendar-home-set><d:href>/calendars/me/</d:href></c:calendar-home-set>",
                )]),
            ),
            ("PROPFIND", "/calendars/me/") => {
                let work = format!(
                    "<d:resourcetype><d:collection/><c:calendar/></d:resourcetype><d:displayname>Work</d:displayname>\
                     <cs:getctag>{}</cs:getctag><a:calendar-color>#16A34AFF</a:calendar-color>\
                     <d:current-user-privilege-set><d:privilege><d:all/></d:privilege></d:current-user-privilege-set>",
                    calendars.version
                );
                let holidays = "<d:resourcetype><d:collection/><c:calendar/></d:resourcetype>\
                     <d:displayname>Holidays</d:displayname><cs:getctag>1</cs:getctag>\
                     <d:current-user-privilege-set><d:privilege><d:read/></d:privilege></d:current-user-privilege-set>";
                (
                    "207 Multi-Status",
                    String::new(),
                    multistatus(&[
                        ("/calendars/me/", "<d:resourcetype><d:collection/></d:resourcetype>"),
                        ("/calendars/me/work/", &work),
                        ("/calendars/me/holidays/", holidays),
                    ]),
                )
            }
            ("REPORT", calendar) => {
                let found: Vec<(String, String)> = calendars
                    .events
                    .iter()
                    .filter(|(path, _)| path.starts_with(calendar))
                    .map(|(path, (etag, text))| {
                        (
                            path.clone(),
                            format!(
                                "<d:getetag>{}</d:getetag><c:calendar-data>{}</c:calendar-data>",
                                xml_escape(etag),
                                xml_escape(text)
                            ),
                        )
                    })
                    .collect();
                let found: Vec<(&str, &str)> = found
                    .iter()
                    .map(|(path, props)| (path.as_str(), props.as_str()))
                    .collect();
                ("207 Multi-Status", String::new(), multistatus(&found))
            }
            ("PUT", path) => {
                let current_etag = calendars.events.get(path).map(|(etag, _)| etag.clone());
                let allowed = match (request.header("if-match"), request.header("if-none-match")) {
                    (Some(if_match), _) => current_etag.as_deref() == Some(if_match),
                    (None, Some("*")) => current_etag.is_none(),
                    _ => true,
                };
                if !allowed {
                    return ("412 Precondition Failed", String::new(), String::new());
                }
                calendars.version += 1;
                let etag = format!("\"{}\"", calendars.version);
                calendars
                    .events
                    .insert(path.to_owned(), (etag.clone(), request.body.clone()));
                ("201 Created", format!("ETag: {etag}\r\n"), String::new())
            }
            ("DELETE", path) => {
                calendars.version += 1;
                match calendars.events.remove(path) {
                    Some(_) => ("204 No Content", String::new(), String::new()),
                    None => ("404 Not Found", String::new(), String::new()),
                }
            }
            _ => ("404 Not Found", String::new(), String::new()),
        }
    }
}

impl Request {
    fn header(&self, name: &str) -> Option<&str> {
        self.headers
            .iter()
            .find(|(header, _)| header.eq_ignore_ascii_case(name))
            .map(|(_, value)| value.as_str())
    }
}

async fn read_request(reader: &mut BufReader<TcpStream>) -> Option<Request> {
    let mut request_line = String::new();
    reader.read_line(&mut request_line).await.ok()?;
    let mut parts = request_line.split_whitespace();
    let method = parts.next()?.to_owned();
    let path = parts.next()?.to_owned();
    let mut headers = Vec::new();
    loop {
        let mut line = String::new();
        reader.read_line(&mut line).await.ok()?;
        let line = line.trim_end();
        if line.is_empty() {
            break;
        }
        if let Some((name, value)) = line.split_once(':') {
            headers.push((name.trim().to_owned(), value.trim().to_owned()));
        }
    }
    let length: usize = headers
        .iter()
        .find(|(name, _)| name.eq_ignore_ascii_case("content-length"))
        .and_then(|(_, value)| value.parse().ok())
        .unwrap_or(0);
    let mut body = vec![0; length];
    reader.read_exact(&mut body).await.ok()?;
    Some(Request {
        method,
        path,
        headers,
        body: String::from_utf8_lossy(&body).into_owned(),
    })
}

fn multistatus(responses: &[(&str, &str)]) -> String {
    let mut body = String::from(
        "<?xml version=\"1.0\"?><d:multistatus xmlns:d=\"DAV:\" xmlns:c=\"urn:ietf:params:xml:ns:caldav\" \
         xmlns:cs=\"http://calendarserver.org/ns/\" xmlns:a=\"http://apple.com/ns/ical/\">",
    );
    for (href, properties) in responses {
        body.push_str(&format!(
            "<d:response><d:href>{href}</d:href><d:propstat><d:prop>{properties}</d:prop>\
             <d:status>HTTP/1.1 200 OK</d:status></d:propstat></d:response>"
        ));
    }
    body.push_str("</d:multistatus>");
    body
}

fn xml_escape(text: &str) -> String {
    text.replace('&', "&amp;")
        .replace('<', "&lt;")
        .replace('>', "&gt;")
        .replace('"', "&quot;")
}
