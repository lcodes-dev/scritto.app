//! The NSH sample's Rust: the shared `scritto_core`, exported to TSX as the
//! `scritto-native` module. Same three-call contract as the other samples:
//! read a whole screen, send an Action, hear which screens changed.
//!
//! Records cross as JSON (the core's types stay free of NSH). `dispatch`
//! returns the changed topics, which the core's `Listener` reports during the
//! call; TSX re-reads those screens.

use std::sync::{Arc, Mutex, OnceLock};

use nsh_core::JsonValue;
use nsh_core::prelude::*;
use scritto_core::{
    Action, BundleCard, Core, Listener, MessageSummary, RowKind, SenderDecision, Topic, TodayRow,
};
use serde_json::json;

#[native_module("scritto-native")]
fn native(registry: &mut Registry) {
    registry.module::<Scritto>();
}

/// Collects the topics the core reports while an action is applied.
struct Changes(Mutex<Vec<Topic>>);

impl Listener for Changes {
    fn changed(&self, topics: Vec<Topic>) {
        self.0.lock().unwrap().extend(topics);
    }
}

struct Shared {
    core: Arc<Core>,
    changes: Arc<Changes>,
}

fn shared() -> &'static Shared {
    static SHARED: OnceLock<Shared> = OnceLock::new();
    SHARED.get_or_init(|| {
        let core = Core::demo();
        let changes = Arc::new(Changes(Mutex::new(Vec::new())));
        core.subscribe(changes.clone());
        Shared { core, changes }
    })
}

/// The mail core (sample): screens in, actions out.
#[module]
pub struct Scritto;

#[module]
impl Scritto {
    /// The core's version string.
    pub fn version() -> String {
        shared().core.version()
    }

    /// The Today screen: greeting, "Needs you" sections, coming up, bundles.
    pub fn today() -> JsonValue {
        let t = shared().core.today();
        json!({
            "greeting": t.greeting,
            "needsYou": t.needs_you.iter().map(|s| json!({
                "title": s.title,
                "rows": s.rows.iter().map(row).collect::<Vec<_>>(),
            })).collect::<Vec<_>>(),
            "comingUp": t.coming_up.iter().map(row).collect::<Vec<_>>(),
            "bundles": t.bundles.iter().map(bundle).collect::<Vec<_>>(),
        })
    }

    /// The Inbox list, filtered by a free-text query ("" for everything).
    pub fn inbox(query: String) -> JsonValue {
        let i = shared().core.inbox(query);
        json!({
            "unread": i.unread,
            "messages": i.messages.iter().map(summary).collect::<Vec<_>>(),
        })
    }

    /// One email, or null when it is gone.
    pub fn message(id: String) -> JsonValue {
        match shared().core.message(id) {
            Ok(m) => json!({
                "summary": summary(&m.summary),
                "to": m.to,
                "dateLabel": m.date_label,
                "htmlBody": m.html_body,
            }),
            Err(_) => JsonValue::Null,
        }
    }

    /// The one write path. `action` is `{ type, id?, decision? }`; returns
    /// the screens that changed ("today", "inbox", "message").
    pub fn dispatch(action: JsonValue) -> Result<Vec<String>, String> {
        let s = |k: &str| action.get(k).and_then(|v| v.as_str()).unwrap_or_default().to_owned();
        let action = match s("type").as_str() {
            "openMessage" => Action::OpenMessage { id: s("id") },
            "markReplied" => Action::MarkReplied { id: s("id") },
            "decideSender" => Action::DecideSender {
                message_id: s("id"),
                decision: match s("decision").as_str() {
                    "allow" => SenderDecision::Allow,
                    "blockSender" => SenderDecision::BlockSender,
                    "blockDomain" => SenderDecision::BlockDomain,
                    other => return Err(format!("unknown decision {other:?}")),
                },
            },
            other => return Err(format!("unknown action {other:?}")),
        };
        let sh = shared();
        sh.changes.0.lock().unwrap().clear();
        sh.core.dispatch(action).map_err(|e| e.to_string())?;
        let mut topics: Vec<String> = sh
            .changes
            .0
            .lock()
            .unwrap()
            .drain(..)
            .map(|t| match t {
                Topic::Today => "today",
                Topic::Inbox => "inbox",
                Topic::Message => "message",
            }
            .to_owned())
            .collect();
        topics.dedup();
        Ok(topics)
    }
}

fn kind(k: &RowKind) -> &'static str {
    match k {
        RowKind::Reply => "reply",
        RowKind::Todo => "todo",
        RowKind::Reminder => "reminder",
        RowKind::NewToRead => "newToRead",
        RowKind::NewSender => "newSender",
        RowKind::Event => "event",
    }
}

fn row(r: &TodayRow) -> JsonValue {
    json!({
        "id": r.id, "kind": kind(&r.kind), "title": r.title, "detail": r.detail,
        "timeLabel": r.time_label, "messageId": r.message_id,
    })
}

fn bundle(b: &BundleCard) -> JsonValue {
    json!({ "name": b.name, "count": b.count, "senders": b.senders })
}

fn summary(m: &MessageSummary) -> JsonValue {
    json!({
        "id": m.id, "account": m.account, "fromName": m.from_name, "fromAddress": m.from_address,
        "subject": m.subject, "preview": m.preview, "timeLabel": m.time_label, "unread": m.unread,
        "hasAttachment": m.has_attachment, "linkedTodo": m.linked_todo,
    })
}
