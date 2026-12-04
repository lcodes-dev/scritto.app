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
// Internal state (never crosses the bridge)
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

// ---------------------------------------------------------------------------
// The bridge surface: one object, one action enum, one listener.
//
// Front ends (SwiftUI via UniFFI, GTK4 directly in Rust) only ever:
//   1. read a whole screen  (`today`, `inbox`, `message`)
//   2. send an `Action`     (`dispatch`)
//   3. hear which screens changed (`Listener::changed`) and re-read them.
// Adding a feature adds an enum variant or a screen record, never new glue.
// ---------------------------------------------------------------------------

/// Everything the user can do. New features add variants here.
#[derive(Debug, Clone, PartialEq, uniffi::Enum)]
pub enum Action {
    /// Opening an email marks it read (the real core syncs this upstream).
    OpenMessage { id: String },
    /// Per the agreed UX, replying also ticks the linked to-do and reminder.
    MarkReplied { id: String },
    /// Approve or block a sender from the "New senders" list.
    DecideSender { message_id: String, decision: SenderDecision },
}

/// A screen whose data changed. Front ends re-read only these.
#[derive(Debug, Clone, Copy, PartialEq, Eq, Hash, uniffi::Enum)]
pub enum Topic {
    Today,
    Inbox,
    Message,
}

/// Implemented by each front end (a Swift class, or a Rust struct in GTK).
/// May be called from any thread: hop to the UI thread before touching UI.
#[uniffi::export(with_foreign)]
pub trait Listener: Send + Sync {
    fn changed(&self, topics: Vec<Topic>);
}

#[derive(Debug, Clone, PartialEq, uniffi::Record)]
pub struct InboxView {
    /// Newest first. Blocked and not-yet-approved senders never appear.
    pub messages: Vec<MessageSummary>,
    pub unread: u32,
}

#[derive(uniffi::Object)]
pub struct Core {
    state: Mutex<State>,
    listeners: Mutex<Vec<Arc<dyn Listener>>>,
}

#[uniffi::export]
impl Core {
    /// A core pre-filled with a small fake mailbox.
    #[uniffi::constructor]
    pub fn demo() -> Arc<Self> {
        Arc::new(Self { state: Mutex::new(demo::state()), listeners: Mutex::new(Vec::new()) })
    }

    pub fn version(&self) -> String {
        format!("scritto_core {}", env!("CARGO_PKG_VERSION"))
    }

    pub fn subscribe(&self, listener: Arc<dyn Listener>) {
        self.listeners.lock().unwrap().push(listener);
    }

    /// The single write entry point. Applies the action locally (local-first:
    /// it never waits on the network) and then tells listeners what changed.
    pub fn dispatch(&self, action: Action) -> Result<(), CoreError> {
        let topics = {
            let mut s = self.state.lock().unwrap();
            apply(&mut s, action)?
        };
        // Lock released before calling out, so listeners may read straight away.
        for l in self.listeners.lock().unwrap().clone() {
            l.changed(topics.clone());
        }
        Ok(())
    }

    // ----- screens (read-only) --------------------------------------------

    /// Everything the Today page shows, in display order.
    pub fn today(&self) -> TodayView {
        let s = self.state.lock().unwrap();
        today_view(&s)
    }

    /// Inbox list filtered by a free-text query ("" = everything).
    pub fn inbox(&self, query: String) -> InboxView {
        let s = self.state.lock().unwrap();
        let q = query.trim().to_lowercase();
        let visible = s.messages.iter().filter(|m| !m.from_new_sender);
        InboxView {
            unread: visible.clone().filter(|m| m.detail.summary.unread).count() as u32,
            messages: visible
                .map(|m| m.detail.summary.clone())
                .filter(|m| {
                    q.is_empty()
                        || [&m.from_name, &m.from_address, &m.subject, &m.preview]
                            .iter()
                            .any(|f| f.to_lowercase().contains(&q))
                })
                .collect(),
        }
    }

    /// One email, for the reading pane.
    pub fn message(&self, id: String) -> Result<MessageDetail, CoreError> {
        let s = self.state.lock().unwrap();
        s.messages
            .iter()
            .find(|m| m.detail.summary.id == id)
            .map(|m| m.detail.clone())
            .ok_or(CoreError::NotFound { id })
    }
}

// ---------------------------------------------------------------------------
// Business rules (plain Rust, no FFI concerns)
// ---------------------------------------------------------------------------

fn apply(s: &mut State, action: Action) -> Result<Vec<Topic>, CoreError> {
    use Topic::*;
    match action {
        Action::OpenMessage { id } => {
            find_mut(s, &id)?.detail.summary.unread = false;
            Ok(vec![Today, Inbox, Message])
        }
        Action::MarkReplied { id } => {
            let m = find_mut(s, &id)?;
            m.needs_reply = false;
            m.detail.summary.unread = false;
            m.detail.summary.linked_todo = None;
            for t in s.todos.iter_mut().filter(|t| t.message_id.as_deref() == Some(&id)) {
                t.done = true;
            }
            for r in s.reminders.iter_mut().filter(|r| r.message_id.as_deref() == Some(&id)) {
                r.done = true;
            }
            Ok(vec![Today, Inbox, Message])
        }
        Action::DecideSender { message_id, decision } => {
            let address = find_mut(s, &message_id)?.detail.summary.from_address.clone();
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
            Ok(vec![Today, Inbox])
        }
    }
}

fn today_view(s: &State) -> TodayView {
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
