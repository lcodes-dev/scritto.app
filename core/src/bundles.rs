//! Bundles keep newsletters and notifications out of the inbox and Today. A
//! message's bundle is guessed from its headers when it arrives; the person can
//! put a sender in a bundle or keep them in the inbox (a sender decision), and
//! people they wrote to are never bundled.

use anyhow::Result;
use jiff::ZonedDateTime;
use mail_parser::Message;
use rusqlite::{Connection, params};
use serde::Serialize;
use ts_rs::TS;

use crate::accounts::NOT_IN_AN_ARCHIVED_ACCOUNT;
use crate::senders::NOT_FROM_A_BLOCKED_SENDER;
use crate::time_labels::short_time_label;

pub const BUNDLES: [(&str, &str); 2] = [("newsletters", "Newsletters"), ("notifications", "Notifications")];

/// An SQL expression for the bundle of a message called `newest`, or NULL.
pub const BUNDLE_OF_NEWEST: &str = "
    (CASE (SELECT decision FROM sender_decisions WHERE sender_or_domain = lower(newest.sender_address))
         WHEN 'newsletters' THEN 'newsletters'
         WHEN 'notifications' THEN 'notifications'
         WHEN 'allowed' THEN NULL
         ELSE CASE WHEN lower(newest.sender_address) IN (SELECT email_address FROM people_i_wrote_to) THEN NULL
                   ELSE newest.bundle_guess END
     END)";

const SENDERS_SHOWN_ON_A_CARD: usize = 3;

/// The words before the @ of addresses that only send automatic mail.
const AUTOMATIC_SENDER_NAMES: [&str; 10] = [
    "noreply",
    "no-reply",
    "donotreply",
    "do-not-reply",
    "notifications",
    "notification",
    "notify",
    "alerts",
    "alert",
    "mailer-daemon",
];

pub fn guess_bundle(parsed: &Message, sender_address: &str) -> Option<&'static str> {
    let header = |name: &str| {
        let header = parsed.headers().get(name)?;
        Some(String::from_utf8_lossy(header.raw_value()).trim().to_lowercase())
    };
    let sender_name = sender_address.split('@').next().unwrap_or_default().to_lowercase();

    let is_sent_automatically = header("Auto-Submitted").is_some_and(|value| value != "no");
    if is_sent_automatically || AUTOMATIC_SENDER_NAMES.contains(&sender_name.as_str()) {
        return Some("notifications");
    }
    let is_sent_to_a_list = header("List-Unsubscribe").is_some()
        || header("List-Id").is_some()
        || header("Precedence").is_some_and(|value| value == "bulk" || value == "list");
    is_sent_to_a_list.then_some("newsletters")
}

pub fn bundle_name(bundle: &str) -> &'static str {
    BUNDLES
        .iter()
        .find(|(id, _)| *id == bundle)
        .map_or("", |(_, name)| *name)
}

#[derive(Debug, Clone, PartialEq, Serialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct BundleCard {
    pub bundle: String,
    pub name: String,
    pub conversation_count: u32,
    pub unread_count: u32,
    /// "The Weekly Desk, Figma and 3 more"
    pub senders: String,
    pub time_label: String,
}

/// The bundles with mail in the inbox.
pub fn read_bundle_cards(connection: &Connection, now: &ZonedDateTime) -> Result<Vec<BundleCard>> {
    let mut cards = Vec::new();
    for (bundle, name) in BUNDLES {
        let mut statement = connection.prepare_cached(&format!(
            "SELECT newest.sender_name, conversations.unread_count > 0, conversations.shown_at
             FROM conversations JOIN messages AS newest ON newest.id = conversations.newest_message_id
             WHERE conversations.is_in_inbox = 1 AND conversations.shown_at <= ?1 AND {NOT_FROM_A_BLOCKED_SENDER}
               AND {NOT_IN_AN_ARCHIVED_ACCOUNT} AND {BUNDLE_OF_NEWEST} = ?2
             ORDER BY conversations.shown_at DESC"
        ))?;
        let conversations = statement
            .query_map(params![now.timestamp().as_second(), bundle], |row| {
                Ok((row.get::<_, String>(0)?, row.get::<_, bool>(1)?, row.get::<_, i64>(2)?))
            })?
            .collect::<rusqlite::Result<Vec<_>>>()?;
        let Some((_, _, newest_shown_at)) = conversations.first() else {
            continue;
        };
        let mut sender_names: Vec<&str> = Vec::new();
        for (sender_name, ..) in &conversations {
            if !sender_names.contains(&sender_name.as_str()) {
                sender_names.push(sender_name);
            }
        }
        cards.push(BundleCard {
            bundle: bundle.to_owned(),
            name: name.to_owned(),
            conversation_count: conversations.len() as u32,
            unread_count: conversations.iter().filter(|(_, is_unread, _)| *is_unread).count() as u32,
            senders: senders_label(&sender_names),
            time_label: short_time_label(*newest_shown_at, now),
        });
    }
    Ok(cards)
}

fn senders_label(sender_names: &[&str]) -> String {
    let shown = sender_names[..sender_names.len().min(SENDERS_SHOWN_ON_A_CARD)].join(", ");
    match sender_names.len().saturating_sub(SENDERS_SHOWN_ON_A_CARD) {
        0 => shown,
        more => format!("{shown} and {more} more"),
    }
}

#[cfg(test)]
mod tests {
    use mail_parser::MessageParser;

    use super::*;

    fn guess(headers: &str, sender_address: &str) -> Option<&'static str> {
        let raw = format!("From: {sender_address}\r\n{headers}Subject: Hi\r\n\r\nHello\r\n");
        guess_bundle(&MessageParser::default().parse(raw.as_bytes()).unwrap(), sender_address)
    }

    #[test]
    fn automatic_mail_is_a_notification_and_list_mail_a_newsletter() {
        assert_eq!(
            guess("Auto-Submitted: auto-generated\r\n", "builds@ci.example"),
            Some("notifications")
        );
        assert_eq!(guess("", "no-reply@shop.example"), Some("notifications"));
        assert_eq!(
            guess("List-Unsubscribe: <https://news.example/u>\r\n", "letters@news.example"),
            Some("newsletters")
        );
        assert_eq!(guess("Precedence: bulk\r\n", "team@news.example"), Some("newsletters"));
        assert_eq!(guess("Auto-Submitted: no\r\n", "anna@example.com"), None);
    }

    #[test]
    fn a_card_names_the_first_senders_and_counts_the_rest() {
        assert_eq!(senders_label(&["Figma"]), "Figma");
        assert_eq!(
            senders_label(&["The Weekly Desk", "Figma", "Stripe", "Notion", "Linear"]),
            "The Weekly Desk, Figma, Stripe and 2 more"
        );
    }
}
