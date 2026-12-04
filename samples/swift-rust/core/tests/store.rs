use scritto_core::*;
use std::sync::{Arc, Mutex};

#[derive(Default)]
struct Recorder(Mutex<Vec<Vec<Topic>>>);
impl Listener for Recorder {
    fn changed(&self, topics: Vec<Topic>) {
        self.0.lock().unwrap().push(topics);
    }
}

fn open(c: &Core, id: &str) -> Result<(), CoreError> {
    c.dispatch(Action::OpenMessage { id: id.into() })
}

#[test]
fn today_has_needs_you_sections_in_order() {
    let t = Core::demo().today();
    let titles: Vec<_> = t.needs_you.iter().map(|s| s.title.as_str()).collect();
    assert_eq!(titles, ["Reply", "To-dos due", "Reminders", "New to read", "New senders"]);
    assert_eq!(t.coming_up.len(), 2);
    assert_eq!(t.bundles.len(), 2);
}

#[test]
fn opening_marks_read_and_notifies() {
    let c = Core::demo();
    let rec = Arc::new(Recorder::default());
    c.subscribe(rec.clone());
    let before = c.inbox("".into()).unread;
    open(&c, "m1").unwrap();
    let d = c.message("m1".into()).unwrap();
    assert!(!d.summary.unread);
    assert!(d.html_body.contains("section 4"));
    assert_eq!(c.inbox("".into()).unread, before - 1);
    assert_eq!(*rec.0.lock().unwrap(), vec![vec![Topic::Today, Topic::Inbox, Topic::Message]]);
}

#[test]
fn replying_ticks_linked_todo_and_reminder() {
    let c = Core::demo();
    c.dispatch(Action::MarkReplied { id: "m1".into() }).unwrap();
    let t = c.today();
    let all: Vec<_> = t.needs_you.iter().flat_map(|s| s.rows.iter()).collect();
    assert!(!all.iter().any(|r| r.message_id.as_deref() == Some("m1")));
    assert!(all.iter().any(|r| r.title == "Book flights for Berlin"));
}

fn decide(c: &Core, id: &str, decision: SenderDecision) {
    c.dispatch(Action::DecideSender { message_id: id.into(), decision }).unwrap();
}

#[test]
fn new_sender_is_hidden_until_allowed() {
    let c = Core::demo();
    assert!(!c.inbox("".into()).messages.iter().any(|m| m.id == "m6"));
    decide(&c, "m6", SenderDecision::Allow);
    assert!(c.inbox("".into()).messages.iter().any(|m| m.id == "m6"));
}

#[test]
fn block_domain_removes_messages() {
    let c = Core::demo();
    decide(&c, "m2", SenderDecision::BlockDomain);
    assert!(!c.inbox("".into()).messages.iter().any(|m| m.from_address.ends_with("@acme.dev")));
}

#[test]
fn search_and_errors() {
    let c = Core::demo();
    assert_eq!(c.inbox("dinner".into()).messages.len(), 1);
    assert_eq!(open(&c, "nope"), Err(CoreError::NotFound { id: "nope".into() }));
    assert!(c.message("nope".into()).is_err());
}
