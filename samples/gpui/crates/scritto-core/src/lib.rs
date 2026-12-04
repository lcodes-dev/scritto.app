//! A toy stand-in for Scritto's Rust core.
//!
//! The real core will own IMAP/JMAP sync, the SQLite store, search, rules and
//! the bundling model. Here it is a fixed in-memory dataset with the same
//! *shape* of API the UI would call: the UI never builds data itself, it asks
//! the core for "the Today view" or "the inbox" and sends commands back
//! (`mark_read`, `toggle_todo`, ...). Keeping that boundary in the sample is
//! the point: the same crate could sit under a Swift or GTK front end.

use std::collections::BTreeMap;

pub type EmailId = u32;
pub type TodoId = u32;

#[derive(Clone, Debug, PartialEq, Eq)]
pub enum Body {
    Text(String),
    /// An HTML body plus the plain-text alternative most mails carry.
    Html { html: String, text: String },
}

impl Body {
    pub fn plain(&self) -> &str {
        match self {
            Body::Text(t) => t,
            Body::Html { text, .. } => text,
        }
    }
}

#[derive(Clone, Debug)]
pub struct Email {
    pub id: EmailId,
    pub account: &'static str,
    pub from_name: &'static str,
    pub from_addr: &'static str,
    pub subject: &'static str,
    pub snippet: &'static str,
    /// Pre-formatted for the sample; the real core would return a timestamp.
    pub when: &'static str,
    pub section: InboxSection,
    pub unread: bool,
    pub needs_reply: bool,
    /// Set when the on-device bundler filed this mail (newsletters, notifications).
    pub bundle: Option<&'static str>,
    pub body: Body,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq, PartialOrd, Ord)]
pub enum InboxSection {
    Today,
    Yesterday,
    EarlierThisWeek,
}

impl InboxSection {
    pub fn label(self) -> &'static str {
        match self {
            InboxSection::Today => "Today",
            InboxSection::Yesterday => "Yesterday",
            InboxSection::EarlierThisWeek => "Earlier this week",
        }
    }
}

#[derive(Clone, Debug)]
pub struct Todo {
    pub id: TodoId,
    pub title: &'static str,
    pub due: &'static str,
    pub done: bool,
    pub email: Option<EmailId>,
}

#[derive(Clone, Debug)]
pub struct Reminder {
    pub title: &'static str,
    pub at: &'static str,
    pub email: Option<EmailId>,
}

#[derive(Clone, Debug)]
pub struct NewSender {
    pub name: &'static str,
    pub addr: &'static str,
    pub subject: &'static str,
}

#[derive(Clone, Debug)]
pub struct Event {
    pub time: &'static str,
    pub title: &'static str,
    pub detail: &'static str,
}

/// One "bundle card" on Today: grouped notifications or newsletters.
#[derive(Clone, Debug)]
pub struct BundleCard {
    pub name: &'static str,
    pub count: usize,
    pub unread: usize,
    pub latest: String,
}

/// Everything the Today page shows, already grouped by the core.
#[derive(Clone, Debug)]
pub struct TodayView {
    pub reply: Vec<Email>,
    pub todos_due: Vec<Todo>,
    pub reminders: Vec<Reminder>,
    pub new_to_read: Vec<Email>,
    pub new_senders: Vec<NewSender>,
    pub coming_up: Vec<Event>,
    pub bundles: Vec<BundleCard>,
}

impl TodayView {
    pub fn needs_you_count(&self) -> usize {
        self.reply.len()
            + self.todos_due.iter().filter(|t| !t.done).count()
            + self.reminders.len()
            + self.new_to_read.len()
            + self.new_senders.len()
    }
}

/// A row in the inbox list: either one email or a collapsed bundle.
#[derive(Clone, Debug)]
pub enum InboxRow {
    Email(Email),
    Bundle(BundleCard),
}

/// A command-palette hit.
#[derive(Clone, Debug)]
pub enum PaletteHit {
    GoToday,
    GoInbox,
    OpenEmail { id: EmailId, label: String },
}

impl PaletteHit {
    pub fn label(&self) -> String {
        match self {
            PaletteHit::GoToday => "Go to Today".into(),
            PaletteHit::GoInbox => "Go to Inbox".into(),
            PaletteHit::OpenEmail { label, .. } => label.clone(),
        }
    }
}

pub struct Store {
    emails: Vec<Email>,
    todos: Vec<Todo>,
    reminders: Vec<Reminder>,
    new_senders: Vec<NewSender>,
    events: Vec<Event>,
}

impl Store {
    /// The fixed demo mailbox.
    pub fn demo() -> Self {
        demo::store()
    }

    pub fn email(&self, id: EmailId) -> Option<&Email> {
        self.emails.iter().find(|e| e.id == id)
    }

    pub fn mark_read(&mut self, id: EmailId) {
        if let Some(e) = self.emails.iter_mut().find(|e| e.id == id) {
            e.unread = false;
        }
    }

    pub fn toggle_todo(&mut self, id: TodoId) {
        if let Some(t) = self.todos.iter_mut().find(|t| t.id == id) {
            t.done = !t.done;
        }
    }

    pub fn unread_count(&self) -> usize {
        self.emails.iter().filter(|e| e.unread && e.bundle.is_none()).count()
    }

    pub fn today(&self) -> TodayView {
        let not_bundled = || self.emails.iter().filter(|e| e.bundle.is_none());
        TodayView {
            reply: not_bundled().filter(|e| e.needs_reply).cloned().collect(),
            todos_due: self.todos.clone(),
            reminders: self.reminders.clone(),
            new_to_read: not_bundled()
                .filter(|e| e.unread && !e.needs_reply && e.section == InboxSection::Today)
                .cloned()
                .collect(),
            new_senders: self.new_senders.clone(),
            coming_up: self.events.clone(),
            bundles: self.bundles(),
        }
    }

    fn bundles(&self) -> Vec<BundleCard> {
        let mut by_name: BTreeMap<&str, Vec<&Email>> = BTreeMap::new();
        for e in &self.emails {
            if let Some(b) = e.bundle {
                by_name.entry(b).or_default().push(e);
            }
        }
        by_name
            .into_iter()
            .map(|(name, mails)| BundleCard {
                name,
                count: mails.len(),
                unread: mails.iter().filter(|e| e.unread).count(),
                latest: mails
                    .iter()
                    .take(3)
                    .map(|e| e.from_name)
                    .collect::<Vec<_>>()
                    .join(", "),
            })
            .collect()
    }

    /// Inbox rows grouped by section; bundles appear once, in the section of
    /// their newest mail.
    pub fn inbox(&self) -> Vec<(InboxSection, Vec<InboxRow>)> {
        let bundles = self.bundles();
        let mut seen_bundles = Vec::new();
        let mut out: BTreeMap<InboxSection, Vec<InboxRow>> = BTreeMap::new();
        for e in &self.emails {
            let rows = out.entry(e.section).or_default();
            match e.bundle {
                None => rows.push(InboxRow::Email(e.clone())),
                Some(b) if !seen_bundles.contains(&b) => {
                    seen_bundles.push(b);
                    if let Some(card) = bundles.iter().find(|c| c.name == b) {
                        rows.push(InboxRow::Bundle(card.clone()));
                    }
                }
                Some(_) => {}
            }
        }
        out.into_iter().collect()
    }

    /// The emails inside one bundle, newest first.
    pub fn bundle_emails(&self, name: &str) -> Vec<Email> {
        self.emails.iter().filter(|e| e.bundle == Some(name)).cloned().collect()
    }

    /// Very small "search": substring match on sender and subject.
    pub fn palette(&self, query: &str) -> Vec<PaletteHit> {
        let q = query.trim().to_lowercase();
        let mut hits = Vec::new();
        for (hit, words) in [(PaletteHit::GoToday, "go to today"), (PaletteHit::GoInbox, "go to inbox")] {
            if q.is_empty() || words.contains(&q) {
                hits.push(hit);
            }
        }
        hits.extend(
            self.emails
                .iter()
                .filter(|e| {
                    q.is_empty()
                        || e.subject.to_lowercase().contains(&q)
                        || e.from_name.to_lowercase().contains(&q)
                })
                .take(8)
                .map(|e| PaletteHit::OpenEmail {
                    id: e.id,
                    label: format!("{}  ·  {}", e.subject, e.from_name),
                }),
        );
        hits
    }
}

mod demo;

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn today_groups_needs_you() {
        let s = Store::demo();
        let t = s.today();
        assert!(!t.reply.is_empty());
        assert!(!t.bundles.is_empty());
        assert!(t.reply.iter().all(|e| e.bundle.is_none()));
    }

    #[test]
    fn inbox_shows_each_bundle_once() {
        let s = Store::demo();
        let bundles: usize = s
            .inbox()
            .iter()
            .flat_map(|(_, rows)| rows)
            .filter(|r| matches!(r, InboxRow::Bundle(_)))
            .count();
        assert_eq!(bundles, s.today().bundles.len());
    }

    #[test]
    fn palette_finds_by_sender() {
        let s = Store::demo();
        assert!(s.palette("marta").iter().any(|h| matches!(h, PaletteHit::OpenEmail { .. })));
    }
}
