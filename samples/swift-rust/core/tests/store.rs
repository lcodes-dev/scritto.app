use scritto_core::*;

#[test]
fn today_has_needs_you_sections_in_order() {
    let s = MailStore::demo();
    let t = s.today();
    let titles: Vec<_> = t.needs_you.iter().map(|s| s.title.as_str()).collect();
    assert_eq!(titles, ["Reply", "To-dos due", "Reminders", "New to read", "New senders"]);
    assert_eq!(t.coming_up.len(), 2);
    assert_eq!(t.bundles.len(), 2);
}

#[test]
fn opening_marks_read() {
    let s = MailStore::demo();
    let before = s.unread_count();
    let d = s.open_message("m1".into()).unwrap();
    assert!(!d.summary.unread);
    assert!(d.html_body.contains("section 4"));
    assert_eq!(s.unread_count(), before - 1);
}

#[test]
fn replying_ticks_linked_todo_and_reminder() {
    let s = MailStore::demo();
    s.mark_replied("m1".into()).unwrap();
    let t = s.today();
    let all: Vec<_> = t.needs_you.iter().flat_map(|s| s.rows.iter()).collect();
    assert!(!all.iter().any(|r| r.message_id.as_deref() == Some("m1")));
    assert!(all.iter().any(|r| r.title == "Book flights for Berlin"));
}

#[test]
fn new_sender_is_hidden_until_allowed() {
    let s = MailStore::demo();
    assert!(!s.inbox().iter().any(|m| m.id == "m6"));
    s.decide_sender("m6".into(), SenderDecision::Allow).unwrap();
    assert!(s.inbox().iter().any(|m| m.id == "m6"));
}

#[test]
fn block_domain_removes_messages() {
    let s = MailStore::demo();
    s.decide_sender("m2".into(), SenderDecision::BlockDomain).unwrap();
    assert!(!s.inbox().iter().any(|m| m.from_address.ends_with("@acme.dev")));
}

#[test]
fn search_and_errors() {
    let s = MailStore::demo();
    assert_eq!(s.search("dinner".into()).len(), 1);
    assert_eq!(s.open_message("nope".into()), Err(CoreError::NotFound { id: "nope".into() }));
}
