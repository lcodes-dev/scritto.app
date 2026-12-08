//! New senders and blocked ones. A sender is new while nobody decided about
//! them, the person never wrote to them, and their first mail is recent.
//! Mail from a blocked address or domain is hidden everywhere.

use anyhow::Result;
use jiff::{ToSpan, ZonedDateTime};
use rusqlite::{Connection, OptionalExtension, params};
use serde::Serialize;
use ts_rs::TS;

use crate::accounts::NOT_IN_AN_ARCHIVED_ACCOUNT;
use crate::bundles::BUNDLE_OF_NEWEST;
use crate::settings;
use crate::time_labels::short_time_label;

/// An SQL condition on a message called `newest`.
pub const NOT_FROM_A_BLOCKED_SENDER: &str = "
    newest.sender_address NOT IN (SELECT sender_or_domain FROM sender_decisions WHERE decision = 'blocked')
    AND '@' || substr(newest.sender_address, instr(newest.sender_address, '@') + 1)
        NOT IN (SELECT sender_or_domain FROM sender_decisions WHERE decision = 'blocked')";

const NEW_FOR_DAYS: i64 = 14;
const MOST_NEW_SENDERS: u32 = 20;

#[derive(Debug, Clone, PartialEq, Serialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct NewSender {
    pub sender_address: String,
    pub sender_name: String,
    /// Their newest conversation in the inbox.
    pub conversation_id: String,
    pub subject: String,
    pub preview: String,
    pub time_label: String,
    /// "Same company as Anna Ferri" when someone you wrote to has an address at their domain.
    pub tag: String,
}

/// Domains anyone can have an address at, so sharing one says nothing.
const SHARED_MAIL_DOMAINS: [&str; 14] = [
    "gmail.com",
    "googlemail.com",
    "outlook.com",
    "hotmail.com",
    "live.com",
    "yahoo.com",
    "icloud.com",
    "me.com",
    "mac.com",
    "proton.me",
    "protonmail.com",
    "fastmail.com",
    "gmx.com",
    "libero.it",
];

/// An SQL condition on a message called `newest`: nobody decided about its
/// sender, the person never wrote to them, and their first mail is recent.
pub fn from_a_new_sender(now: &ZonedDateTime) -> Result<String> {
    let new_since = now.checked_sub(NEW_FOR_DAYS.days())?.timestamp().as_second();
    Ok(format!(
        "newest.sender_address NOT IN (SELECT sender_or_domain FROM sender_decisions)
         AND newest.sender_address NOT IN (SELECT email_address FROM people_i_wrote_to)
         AND newest.sender_address NOT IN (SELECT email_address FROM accounts)
         AND (SELECT min(received_at) FROM messages WHERE sender_address = newest.sender_address) >= {new_since}"
    ))
}

/// Empty while the person lets new senders straight into the inbox.
pub fn read_new_senders(connection: &Connection, now: &ZonedDateTime) -> Result<Vec<NewSender>> {
    if !settings::is_on(connection, "hold_new_senders")? {
        return Ok(Vec::new());
    }
    let mut statement = connection.prepare(&format!(
        "SELECT newest.sender_address, newest.sender_name, conversations.id, newest.subject, newest.preview,
                max(conversations.shown_at) AS shown_at
         FROM conversations JOIN messages AS newest ON newest.id = conversations.newest_message_id
         WHERE conversations.is_in_inbox = 1 AND conversations.shown_at <= ?1 AND newest.mailbox = 'inbox'
           AND {NOT_FROM_A_BLOCKED_SENDER} AND {BUNDLE_OF_NEWEST} IS NULL AND {NOT_IN_AN_ARCHIVED_ACCOUNT}
           AND {from_a_new_sender}
         GROUP BY newest.sender_address
         ORDER BY shown_at DESC
         LIMIT ?2",
        from_a_new_sender = from_a_new_sender(now)?
    ))?;
    let mut new_senders: Vec<NewSender> = statement
        .query_map(params![now.timestamp().as_second(), MOST_NEW_SENDERS], |row| {
            Ok(NewSender {
                sender_address: row.get(0)?,
                sender_name: row.get(1)?,
                conversation_id: row.get(2)?,
                subject: crate::subject::shown_subject(&row.get::<_, String>(3)?),
                preview: row.get(4)?,
                time_label: short_time_label(row.get(5)?, now),
                tag: String::new(),
            })
        })?
        .collect::<rusqlite::Result<Vec<_>>>()?;
    for sender in &mut new_senders {
        if let Some(colleague) = someone_you_wrote_to_at_the_same_domain(connection, &sender.sender_address)? {
            sender.tag = format!("Same company as {colleague}");
        }
    }
    Ok(new_senders)
}

fn someone_you_wrote_to_at_the_same_domain(connection: &Connection, sender_address: &str) -> Result<Option<String>> {
    let domain = sender_address.rsplit('@').next().unwrap_or_default().to_lowercase();
    if domain.is_empty() || SHARED_MAIL_DOMAINS.contains(&domain.as_str()) {
        return Ok(None);
    }
    let colleague = connection
        .query_row(
            "SELECT coalesce(nullif(messages.sender_name, ''), people_i_wrote_to.email_address)
             FROM people_i_wrote_to LEFT JOIN messages ON messages.sender_address = people_i_wrote_to.email_address
             WHERE people_i_wrote_to.email_address LIKE '%@' || ?1
             ORDER BY messages.received_at DESC LIMIT 1",
            params![domain],
            |row| row.get(0),
        )
        .optional()?;
    Ok(colleague)
}
