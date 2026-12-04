//! Scritto core (sample).
//!
//! A tiny, in-memory stand-in for the real mail engine. It owns all state and
//! business rules; the Swift app only renders what it gets back and calls
//! methods when the user acts. Everything crossing the boundary is a plain
//! record, so the same API can back a GTK4 front end later.

use std::sync::{Arc, Mutex};

mod demo;

uniffi::setup_scaffolding!();

// ---------------------------------------------------------------------------
// Records exposed to Swift (become Swift structs / enums)
// ---------------------------------------------------------------------------

#[derive(Debug, Clone, PartialEq, uniffi::Record)]
pub struct MessageSummary {
    pub id: String,
    pub account: String,
    pub from_name: String,
    pub from_address: String,
    pub subject: String,
    pub preview: String,
    /// Short label already formatted for the list ("09:14", "Tue", "3 Nov").
    pub time_label: String,
    pub unread: bool,
    pub has_attachment: bool,
    /// Title of the to-do linked to this email, if any (shown as a chip).
    pub linked_todo: Option<String>,
}

#[derive(Debug, Clone, PartialEq, uniffi::Record)]
pub struct MessageDetail {
    pub summary: MessageSummary,
    pub to: Vec<String>,
    pub date_label: String,
    /// Sanitised HTML body (rendered by WKWebView on macOS).
    pub html_body: String,
}

#[derive(Debug, Clone, PartialEq, uniffi::Enum)]
pub enum RowKind {
    Reply,
    Todo,
    Reminder,
    NewToRead,
    NewSender,
    Event,
}

#[derive(Debug, Clone, PartialEq, uniffi::Record)]
pub struct TodayRow {
    pub id: String,
    pub kind: RowKind,
    pub title: String,
    pub detail: String,
    pub time_label: String,
    /// Email this row points to, so a click can open it.
    pub message_id: Option<String>,
}

#[derive(Debug, Clone, PartialEq, uniffi::Record)]
pub struct TodaySection {
    pub title: String,
    pub rows: Vec<TodayRow>,
}

#[derive(Debug, Clone, PartialEq, uniffi::Record)]
pub struct BundleCard {
    pub name: String,
    pub count: u32,
    pub senders: Vec<String>,
}

#[derive(Debug, Clone, PartialEq, uniffi::Record)]
pub struct TodayView {
    pub greeting: String,
    pub needs_you: Vec<TodaySection>,
    pub coming_up: Vec<TodayRow>,
    pub bundles: Vec<BundleCard>,
}

#[derive(Debug, Clone, PartialEq, uniffi::Enum)]
pub enum SenderDecision {
    Allow,
    BlockSender,
    BlockDomain,
}

#[derive(Debug, PartialEq, uniffi::Error)]
pub enum CoreError {
    NotFound { id: String },
}

impl std::error::Error for CoreError {}

impl std::fmt::Display for CoreError {
    fn fmt(&self, f: &mut std::fmt::Formatter<'_>) -> std::fmt::Result {
        match self {
            CoreError::NotFound { id } => write!(f, "no item with id {id}"),
        }
    }
}

// ---------------------------------------------------------------------------
// The store (becomes a Swift class backed by an Arc)
// ---------------------------------------------------------------------------

#[derive(Debug, Clone)]
pub(crate) struct Message {
    pub detail: MessageDetail,
    pub needs_reply: bool,
    pub from_new_sender: bool,
}

#[derive(Debug, Clone)]
pub(crate) struct Todo {
    pub id: String,
    pub title: String,
    pub due_label: String,
    pub message_id: Option<String>,
    pub done: bool,
}

#[derive(Debug, Clone)]
pub(crate) struct Reminder {
    pub id: String,
    pub title: String,
    pub time_label: String,
    pub message_id: Option<String>,
    pub done: bool,
}

#[derive(Debug, Default)]
pub(crate) struct State {
    pub messages: Vec<Message>,
    pub todos: Vec<Todo>,
    pub reminders: Vec<Reminder>,
    pub events: Vec<TodayRow>,
    pub bundles: Vec<BundleCard>,
    pub blocked: Vec<String>,
}

#[derive(uniffi::Object)]
pub struct MailStore {
    state: Mutex<State>,
}

#[uniffi::export]
impl MailStore {
    /// A store pre-filled with a small fake mailbox.
    #[uniffi::constructor]
    pub fn demo() -> Arc<Self> {
        Arc::new(Self { state: Mutex::new(demo::state()) })
    }

    /// Everything the Today page shows, in display order.
    pub fn today(&self) -> TodayView {
        let s = self.state.lock().unwrap();

        let reply: Vec<TodayRow> = s
            .messages
            .iter()
            .filter(|m| m.needs_reply)
            .map(|m| row(&m.detail.summary, RowKind::Reply, ""))
            .collect();

        let todos: Vec<TodayRow> = s
            .todos
            .iter()
            .filter(|t| !t.done)
            .map(|t| TodayRow {
                id: t.id.clone(),
                kind: RowKind::Todo,
                title: t.title.clone(),
                detail: "To-do".into(),
                time_label: t.due_label.clone(),
                message_id: t.message_id.clone(),
            })
            .collect();

        let reminders: Vec<TodayRow> = s
            .reminders
            .iter()
            .filter(|r| !r.done)
            .map(|r| TodayRow {
                id: r.id.clone(),
                kind: RowKind::Reminder,
                title: r.title.clone(),
                detail: "Reminder".into(),
                time_label: r.time_label.clone(),
                message_id: r.message_id.clone(),
            })
            .collect();

        let new_to_read: Vec<TodayRow> = s
            .messages
            .iter()
            .filter(|m| m.detail.summary.unread && !m.needs_reply && !m.from_new_sender)
            .map(|m| row(&m.detail.summary, RowKind::NewToRead, &m.detail.summary.from_name))
            .collect();

        let new_senders: Vec<TodayRow> = s
            .messages
            .iter()
            .filter(|m| m.from_new_sender)
            .map(|m| {
                let mut r = row(&m.detail.summary, RowKind::NewSender, "");
                r.title = m.detail.summary.from_name.clone();
                r.detail = m.detail.summary.from_address.clone();
                r
            })
            .collect();

        let needs_you = [
            ("Reply", reply),
            ("To-dos due", todos),
            ("Reminders", reminders),
            ("New to read", new_to_read),
            ("New senders", new_senders),
        ]
        .into_iter()
        .filter(|(_, rows)| !rows.is_empty())
        .map(|(title, rows)| TodaySection { title: title.into(), rows })
        .collect();

        TodayView {
            greeting: "Good morning".into(),
            needs_you,
            coming_up: s.events.clone(),
            bundles: s.bundles.clone(),
        }
    }

    /// Inbox list, newest first. Blocked senders never appear.
    pub fn inbox(&self) -> Vec<MessageSummary> {
        let s = self.state.lock().unwrap();
        s.messages
            .iter()
            .filter(|m| !m.from_new_sender)
            .map(|m| m.detail.summary.clone())
            .collect()
    }

    /// Case-insensitive search over sender, subject and preview.
    pub fn search(&self, query: String) -> Vec<MessageSummary> {
        let q = query.trim().to_lowercase();
        if q.is_empty() {
            return self.inbox();
        }
        self.inbox()
            .into_iter()
            .filter(|m| {
                [&m.from_name, &m.from_address, &m.subject, &m.preview]
                    .iter()
                    .any(|f| f.to_lowercase().contains(&q))
            })
            .collect()
    }

    /// Opens an email. Marks it read (the real app would sync this upstream).
    pub fn open_message(&self, id: String) -> Result<MessageDetail, CoreError> {
        let mut s = self.state.lock().unwrap();
        let m = find_mut(&mut s, &id)?;
        m.detail.summary.unread = false;
        Ok(m.detail.clone())
    }

    /// Records that the user replied. Per the agreed UX this also ticks the
    /// linked to-do and reminder.
    pub fn mark_replied(&self, id: String) -> Result<(), CoreError> {
        let mut s = self.state.lock().unwrap();
        let m = find_mut(&mut s, &id)?;
        m.needs_reply = false;
        m.detail.summary.unread = false;
        m.detail.summary.linked_todo = None;
        for t in s.todos.iter_mut().filter(|t| t.message_id.as_deref() == Some(&id)) {
            t.done = true;
        }
        for r in s.reminders.iter_mut().filter(|r| r.message_id.as_deref() == Some(&id)) {
            r.done = true;
        }
        Ok(())
    }

    /// Approve or block a sender from the "New senders" list.
    pub fn decide_sender(&self, message_id: String, decision: SenderDecision) -> Result<(), CoreError> {
        let mut s = self.state.lock().unwrap();
        let address = find_mut(&mut s, &message_id)?.detail.summary.from_address.clone();
        let domain = address.split('@').nth(1).unwrap_or_default().to_string();
        match decision {
            SenderDecision::Allow => {
                for m in s.messages.iter_mut().filter(|m| m.detail.summary.from_address == address) {
                    m.from_new_sender = false;
                }
            }
            SenderDecision::BlockSender => {
                s.messages.retain(|m| m.detail.summary.from_address != address);
                s.blocked.push(address);
            }
            SenderDecision::BlockDomain => {
                let suffix = format!("@{domain}");
                s.messages.retain(|m| !m.detail.summary.from_address.ends_with(&suffix));
                s.blocked.push(suffix);
            }
        }
        Ok(())
    }

    pub fn unread_count(&self) -> u32 {
        let s = self.state.lock().unwrap();
        s.messages.iter().filter(|m| !m.from_new_sender && m.detail.summary.unread).count() as u32
    }
}

/// Version string, to check the bridge works from Swift.
#[uniffi::export]
pub fn core_version() -> String {
    format!("scritto_core {}", env!("CARGO_PKG_VERSION"))
}

fn row(m: &MessageSummary, kind: RowKind, detail: &str) -> TodayRow {
    TodayRow {
        id: format!("row-{}", m.id),
        kind,
        title: m.subject.clone(),
        detail: if detail.is_empty() { m.from_name.clone() } else { detail.to_string() },
        time_label: m.time_label.clone(),
        message_id: Some(m.id.clone()),
    }
}

fn find_mut<'a>(s: &'a mut State, id: &str) -> Result<&'a mut Message, CoreError> {
    s.messages
        .iter_mut()
        .find(|m| m.detail.summary.id == id)
        .ok_or_else(|| CoreError::NotFound { id: id.to_string() })
}
