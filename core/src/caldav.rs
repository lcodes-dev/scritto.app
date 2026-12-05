//! Talking to CalDAV servers (RFC 4791 on top of WebDAV, RFC 4918): finding
//! the person's calendars, reading their events and saving changes.

use anyhow::{Context, Result, bail};
use reqwest::header::{CONTENT_TYPE, ETAG, IF_MATCH, IF_NONE_MATCH, LOCATION};
use reqwest::{Method, StatusCode, Url};
use roxmltree::{Document, Node};

const DAV: &str = "DAV:";
const CALDAV: &str = "urn:ietf:params:xml:ns:caldav";
const CALENDAR_SERVER: &str = "http://calendarserver.org/ns/";
const APPLE_ICAL: &str = "http://apple.com/ns/ical/";

const MOST_REDIRECTS: usize = 5;

pub enum CalendarSignIn {
    Password { user_name: String, password: String },
    AccessToken(String),
}

#[derive(Debug, Clone, PartialEq)]
pub struct RemoteCalendar {
    pub address: String,
    pub name: String,
    pub colour: Option<String>,
    /// Changes whenever anything in the calendar changes.
    pub version: String,
    pub is_read_only: bool,
}

#[derive(Debug, Clone, PartialEq)]
pub struct RemoteEvent {
    pub address: String,
    pub etag: String,
    pub ical_text: String,
}

/// Where the account's calendars are, then the calendars themselves. The
/// address can be the server, the person's principal or their calendar home.
pub async fn find_calendars(start_address: &str, sign_in: &CalendarSignIn) -> Result<Vec<RemoteCalendar>> {
    let start = Url::parse(start_address).with_context(|| format!("{start_address} isn't a web address."))?;
    let well_known = start.join("/.well-known/caldav")?;
    let mut principal = None;
    for candidate in [&start, &well_known] {
        if let Ok(found) = find_property_address(candidate, sign_in, DAV, "current-user-principal").await {
            principal = Some(found);
            break;
        }
    }
    let Some(principal) = principal else {
        bail!("No calendars were found at {start_address}. Check the address and the password.");
    };
    let home = find_property_address(&principal, sign_in, CALDAV, "calendar-home-set").await?;

    let body = r#"<?xml version="1.0" encoding="utf-8"?>
<d:propfind xmlns:d="DAV:" xmlns:c="urn:ietf:params:xml:ns:caldav" xmlns:cs="http://calendarserver.org/ns/" xmlns:a="http://apple.com/ns/ical/">
  <d:prop>
    <d:resourcetype/><d:displayname/><d:sync-token/><cs:getctag/><a:calendar-color/>
    <c:supported-calendar-component-set/><d:current-user-privilege-set/>
  </d:prop>
</d:propfind>"#;
    let (address, multistatus) = send(Method::from_bytes(b"PROPFIND")?, &home, sign_in, Some(body), Some("1")).await?;
    let document = Document::parse(&multistatus)?;
    let mut calendars = Vec::new();
    for response in responses(&document) {
        let Some(properties) = found_properties(response) else {
            continue;
        };
        let is_calendar =
            child(properties, DAV, "resourcetype").is_some_and(|kinds| child(kinds, CALDAV, "calendar").is_some());
        let holds_events = child(properties, CALDAV, "supported-calendar-component-set").is_none_or(|set| {
            set.children()
                .any(|component| component.attribute("name") == Some("VEVENT"))
        });
        if !is_calendar || !holds_events {
            continue;
        }
        let Some(href) = child(response, DAV, "href").and_then(|href| href.text()) else {
            continue;
        };
        let calendar_address = address.join(href.trim())?;
        let name = child(properties, DAV, "displayname")
            .and_then(|name| name.text())
            .map(str::to_owned)
            .unwrap_or_else(|| last_path_part(&calendar_address));
        let version = child(properties, CALENDAR_SERVER, "getctag")
            .or_else(|| child(properties, DAV, "sync-token"))
            .and_then(|version| version.text())
            .unwrap_or_default();
        let is_read_only = child(properties, DAV, "current-user-privilege-set").is_some_and(|privileges| {
            !privileges.descendants().any(|privilege| {
                privilege.tag_name().namespace() == Some(DAV)
                    && matches!(privilege.tag_name().name(), "write" | "write-content" | "all" | "bind")
            })
        });
        calendars.push(RemoteCalendar {
            address: calendar_address.to_string(),
            name,
            colour: child(properties, APPLE_ICAL, "calendar-color")
                .and_then(|colour| colour.text())
                .map(|colour| colour.trim().chars().take(7).collect()),
            version: version.to_owned(),
            is_read_only,
        });
    }
    Ok(calendars)
}

/// The events that happen between `from` and `until` (Unix seconds), repeating ones included.
pub async fn read_events(
    calendar_address: &str,
    sign_in: &CalendarSignIn,
    from: i64,
    until: i64,
) -> Result<Vec<RemoteEvent>> {
    let body = format!(
        r#"<?xml version="1.0" encoding="utf-8"?>
<c:calendar-query xmlns:d="DAV:" xmlns:c="urn:ietf:params:xml:ns:caldav">
  <d:prop><d:getetag/><c:calendar-data/></d:prop>
  <c:filter>
    <c:comp-filter name="VCALENDAR">
      <c:comp-filter name="VEVENT"><c:time-range start="{}" end="{}"/></c:comp-filter>
    </c:comp-filter>
  </c:filter>
</c:calendar-query>"#,
        utc_text(from),
        utc_text(until)
    );
    let calendar = Url::parse(calendar_address)?;
    let (address, multistatus) = send(
        Method::from_bytes(b"REPORT")?,
        &calendar,
        sign_in,
        Some(&body),
        Some("1"),
    )
    .await?;
    let document = Document::parse(&multistatus)?;
    let mut events = Vec::new();
    for response in responses(&document) {
        let (Some(href), Some(properties)) = (
            child(response, DAV, "href").and_then(|href| href.text()),
            found_properties(response),
        ) else {
            continue;
        };
        let Some(ical_text) = child(properties, CALDAV, "calendar-data").and_then(|data| data.text()) else {
            continue;
        };
        events.push(RemoteEvent {
            address: address.join(href.trim())?.to_string(),
            etag: child(properties, DAV, "getetag")
                .and_then(|etag| etag.text())
                .unwrap_or_default()
                .to_owned(),
            ical_text: ical_text.to_owned(),
        });
    }
    Ok(events)
}

pub enum UploadResult {
    /// With the server's new version of it, when the server says.
    Saved(Option<String>),
    /// Someone changed it on the server first: their version wins.
    ChangedOnTheServer,
}

/// Saves an event: over the version Scritto has (`etag`), or as a new one.
pub async fn upload_event(
    event_address: &str,
    ical_text: &str,
    etag: Option<&str>,
    sign_in: &CalendarSignIn,
) -> Result<UploadResult> {
    let request = signed_in(reqwest::Client::new().put(event_address), sign_in)
        .header(CONTENT_TYPE, "text/calendar; charset=utf-8")
        .body(ical_text.to_owned());
    let request = match etag {
        Some(etag) => request.header(IF_MATCH, etag),
        None => request.header(IF_NONE_MATCH, "*"),
    };
    let response = request.send().await?;
    if response.status() == StatusCode::PRECONDITION_FAILED {
        return Ok(UploadResult::ChangedOnTheServer);
    }
    let response = response.error_for_status()?;
    let new_etag = response
        .headers()
        .get(ETAG)
        .and_then(|etag| etag.to_str().ok())
        .map(str::to_owned);
    Ok(UploadResult::Saved(new_etag))
}

/// An event already gone from the server counts as deleted.
pub async fn delete_event(event_address: &str, etag: Option<&str>, sign_in: &CalendarSignIn) -> Result<()> {
    let mut request = signed_in(reqwest::Client::new().delete(event_address), sign_in);
    if let Some(etag) = etag {
        request = request.header(IF_MATCH, etag);
    }
    let response = request.send().await?;
    if matches!(
        response.status(),
        StatusCode::NOT_FOUND | StatusCode::GONE | StatusCode::PRECONDITION_FAILED
    ) {
        return Ok(());
    }
    response.error_for_status()?;
    Ok(())
}

/// Where a new event of the calendar is saved.
pub fn new_event_address(calendar_address: &str, uid: &str) -> Result<String> {
    let mut calendar = Url::parse(calendar_address)?;
    if !calendar.path().ends_with('/') {
        calendar.set_path(&format!("{}/", calendar.path()));
    }
    let file_name: String = uid
        .chars()
        .map(|character| {
            if character.is_ascii_alphanumeric() || "-_.".contains(character) {
                character
            } else {
                '-'
            }
        })
        .collect();
    Ok(calendar.join(&format!("{file_name}.ics"))?.to_string())
}

/// Asks for one property holding an address (such as the principal) and returns that address.
async fn find_property_address(
    address: &Url,
    sign_in: &CalendarSignIn,
    namespace: &str,
    property: &str,
) -> Result<Url> {
    let prefix = if namespace == DAV { "d" } else { "c" };
    let body = format!(
        r#"<?xml version="1.0" encoding="utf-8"?>
<d:propfind xmlns:d="DAV:" xmlns:c="urn:ietf:params:xml:ns:caldav"><d:prop><{prefix}:{property}/></d:prop></d:propfind>"#
    );
    let (final_address, multistatus) = send(
        Method::from_bytes(b"PROPFIND")?,
        address,
        sign_in,
        Some(&body),
        Some("0"),
    )
    .await?;
    let document = Document::parse(&multistatus)?;
    let href = responses(&document)
        .filter_map(found_properties)
        .filter_map(|properties| child(properties, namespace, property))
        .find_map(|found| child(found, DAV, "href").and_then(|href| href.text()));
    match href {
        Some(href) => Ok(final_address.join(href.trim())?),
        None => bail!("{address} has no {property}"),
    }
}

/// Sends a WebDAV request, following redirects with the same method, and
/// returns the address that answered with the answer's text.
async fn send(
    method: Method,
    address: &Url,
    sign_in: &CalendarSignIn,
    body: Option<&str>,
    depth: Option<&str>,
) -> Result<(Url, String)> {
    let client = reqwest::Client::builder()
        .redirect(reqwest::redirect::Policy::none())
        .build()?;
    let mut address = address.clone();
    for _ in 0..MOST_REDIRECTS {
        let mut request = signed_in(client.request(method.clone(), address.clone()), sign_in)
            .header(CONTENT_TYPE, "application/xml; charset=utf-8");
        if let Some(depth) = depth {
            request = request.header("Depth", depth);
        }
        if let Some(body) = body {
            request = request.body(body.to_owned());
        }
        let response = request.send().await?;
        if response.status().is_redirection()
            && let Some(location) = response
                .headers()
                .get(LOCATION)
                .and_then(|location| location.to_str().ok())
        {
            address = address.join(location)?;
            continue;
        }
        if response.status() == StatusCode::UNAUTHORIZED {
            bail!("The calendar server didn't accept the sign-in. Check the password.");
        }
        let response = response.error_for_status()?;
        return Ok((address, response.text().await?));
    }
    bail!("{address} sends to other addresses too many times.")
}

fn signed_in(request: reqwest::RequestBuilder, sign_in: &CalendarSignIn) -> reqwest::RequestBuilder {
    match sign_in {
        CalendarSignIn::Password { user_name, password } => request.basic_auth(user_name, Some(password)),
        CalendarSignIn::AccessToken(token) => request.bearer_auth(token),
    }
}

fn responses<'a>(document: &'a Document) -> impl Iterator<Item = Node<'a, 'a>> {
    document
        .descendants()
        .filter(|node| node.has_tag_name((DAV, "response")))
}

/// The properties the server found (status 200) in a response.
fn found_properties<'a>(response: Node<'a, 'a>) -> Option<Node<'a, 'a>> {
    response
        .children()
        .filter(|propstat| propstat.has_tag_name((DAV, "propstat")))
        .find(|propstat| {
            child(*propstat, DAV, "status")
                .and_then(|status| status.text())
                .is_none_or(|status| status.contains(" 200"))
        })
        .and_then(|propstat| child(propstat, DAV, "prop"))
}

fn child<'a>(node: Node<'a, 'a>, namespace: &str, name: &str) -> Option<Node<'a, 'a>> {
    node.children().find(|child| child.has_tag_name((namespace, name)))
}

fn last_path_part(address: &Url) -> String {
    address
        .path_segments()
        .and_then(|mut parts| parts.rfind(|part| !part.is_empty()))
        .unwrap_or("Calendar")
        .to_owned()
}

fn utc_text(unix_seconds: i64) -> String {
    jiff::Timestamp::from_second(unix_seconds)
        .unwrap_or(jiff::Timestamp::UNIX_EPOCH)
        .strftime("%Y%m%dT%H%M%SZ")
        .to_string()
}
