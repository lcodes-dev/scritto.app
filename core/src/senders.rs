//! New senders and blocked ones. A sender is new while nobody decided about
//! them, the person never wrote to them, and their first mail is recent.
//! Mail from a blocked address or domain is hidden everywhere.

use anyhow::Result;
use jiff::{ToSpan, ZonedDateTime};
use rusqlite::{Connection, params};
use serde::Serialize;
use ts_rs::TS;

use crate::accounts::NOT_IN_AN_ARCHIVED_ACCOUNT;
use crate::bundles::BUNDLE_OF_NEWEST;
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
    pub time_label: String,
}

pub fn read_new_senders(connection: &Connection, now: &ZonedDateTime) -> Result<Vec<NewSender>> {
    let new_since = now.checked_sub(NEW_FOR_DAYS.days())?.timestamp().as_second();
    let mut statement = connection.prepare(&format!(
        "SELECT newest.sender_address, newest.sender_name, conversations.id, newest.subject,
                max(conversations.shown_at) AS shown_at
         FROM conversations JOIN messages AS newest ON newest.id = conversations.newest_message_id
         WHERE conversations.is_in_inbox = 1 AND conversations.shown_at <= ?1 AND newest.mailbox = 'inbox'
           AND {NOT_FROM_A_BLOCKED_SENDER} AND {BUNDLE_OF_NEWEST} IS NULL AND {NOT_IN_AN_ARCHIVED_ACCOUNT}
           AND newest.sender_address NOT IN (SELECT sender_or_domain FROM sender_decisions)
           AND newest.sender_address NOT IN (SELECT email_address FROM people_i_wrote_to)
           AND newest.sender_address NOT IN (SELECT email_address FROM accounts)
           AND (SELECT min(received_at) FROM messages WHERE sender_address = newest.sender_address) >= ?2
         GROUP BY newest.sender_address
         ORDER BY shown_at DESC
         LIMIT ?3"
    ))?;
    let new_senders = statement
        .query_map(
            params![now.timestamp().as_second(), new_since, MOST_NEW_SENDERS],
            |row| {
                Ok(NewSender {
                    sender_address: row.get(0)?,
                    sender_name: row.get(1)?,
                    conversation_id: row.get(2)?,
                    subject: row.get(3)?,
                    time_label: short_time_label(row.get(4)?, now),
                })
            },
        )?
        .collect::<rusqlite::Result<Vec<_>>>()?;
    Ok(new_senders)
}
