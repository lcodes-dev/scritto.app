use anyhow::Result;
use jiff::{ToSpan, ZonedDateTime};
use rusqlite::{Connection, params};
use serde::Serialize;
use ts_rs::TS;

use crate::senders::{NOT_FROM_A_BLOCKED_SENDER, NewSender, read_new_senders};
use crate::time_labels::{long_date_label, short_time_label};

#[derive(Debug, Clone, PartialEq, Serialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct TodayScreen {
    pub date_title: String,
    pub summary: String,
    /// Emails that couldn't be sent, shown first.
    pub not_sent: Vec<NotSentEmail>,
    pub needs_you: Vec<TodaySection>,
    /// Sent emails nobody replied to in the days the person chose.
    pub no_reply_yet: Vec<NoReplyYet>,
    /// Senders to allow or block, shown after the other sections.
    pub new_senders: Vec<NewSender>,
}

#[derive(Debug, Clone, PartialEq, Serialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct NotSentEmail {
    pub draft_id: String,
    pub subject: String,
    pub send_problem: String,
}

#[derive(Debug, Clone, PartialEq, Serialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct NoReplyYet {
    pub message_id: String,
    pub conversation_id: String,
    /// Who it was sent to.
    pub recipients: String,
    pub subject: String,
    /// When it was sent.
    pub time_label: String,
}

#[derive(Debug, Clone, PartialEq, Serialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct TodaySection {
    pub title: String,
    pub rows: Vec<TodayRow>,
}

#[derive(Debug, Clone, PartialEq, Serialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct TodayRow {
    pub conversation_id: String,
    pub title: String,
    pub detail: String,
    pub time_label: String,
}

const MOST_ROWS_PER_SECTION: u32 = 20;

pub fn read_today_screen(connection: &Connection, now: &ZonedDateTime) -> Result<TodayScreen> {
    let new_senders = read_new_senders(connection, now)?;
    let is_from_a_new_sender = |row: &TodayRow| {
        new_senders
            .iter()
            .any(|sender| sender.conversation_id == row.conversation_id)
    };

    let one_week_ago = now.checked_sub(7.days())?.timestamp().as_second();
    let mut to_read = read_rows(
        connection,
        "conversations.unread_count > 0 AND conversations.shown_at >= ?2",
        one_week_ago,
        now,
    )?;
    to_read.retain(|row| !is_from_a_new_sender(row));

    let two_days_ago = now.checked_sub(2.days())?.timestamp().as_second();
    let back_from_later = read_rows(connection, "conversations.later_until >= ?2", two_days_ago, now)?;

    let needs_you: Vec<TodaySection> = [("Back from Later", back_from_later), ("To read", to_read)]
        .into_iter()
        .filter(|(_, rows)| !rows.is_empty())
        .map(|(title, rows)| TodaySection {
            title: title.to_owned(),
            rows,
        })
        .collect();

    let mut today = TodayScreen {
        date_title: long_date_label(now),
        summary: String::new(),
        not_sent: read_not_sent_emails(connection)?,
        needs_you,
        no_reply_yet: read_no_reply_yet(connection, now)?,
        new_senders,
    };
    today.summary = match today.things_needing_you() {
        0 => "Nothing needs you right now".to_owned(),
        1 => "1 thing needs you".to_owned(),
        count => format!("{count} things need you"),
    };
    Ok(today)
}

impl TodayScreen {
    pub fn things_needing_you(&self) -> usize {
        self.not_sent.len()
            + self.needs_you.iter().map(|section| section.rows.len()).sum::<usize>()
            + self.no_reply_yet.len()
            + self.new_senders.len()
    }
}

fn read_not_sent_emails(connection: &Connection) -> Result<Vec<NotSentEmail>> {
    let mut statement = connection
        .prepare("SELECT id, subject, send_problem FROM drafts WHERE send_problem != '' ORDER BY updated_at DESC")?;
    let not_sent = statement
        .query_map([], |row| {
            let subject: String = row.get(1)?;
            Ok(NotSentEmail {
                draft_id: row.get(0)?,
                subject: if subject.is_empty() {
                    "(no subject)".to_owned()
                } else {
                    subject
                },
                send_problem: row.get(2)?,
            })
        })?
        .collect::<rusqlite::Result<Vec<_>>>()?;
    Ok(not_sent)
}

/// A reply is any later message in the conversation from someone else.
fn read_no_reply_yet(connection: &Connection, now: &ZonedDateTime) -> Result<Vec<NoReplyYet>> {
    let mut statement = connection.prepare(
        "SELECT sent.id, sent.conversation_id, sent.recipients, sent.subject, sent.received_at
         FROM follow_ups JOIN messages AS sent ON sent.id = follow_ups.message_id
         WHERE follow_ups.due_at <= ?1
           AND NOT EXISTS (
               SELECT 1 FROM messages AS reply
               WHERE reply.conversation_id = sent.conversation_id AND reply.received_at > sent.received_at
                 AND reply.sender_address NOT IN (SELECT lower(email_address) FROM sender_addresses))
         ORDER BY follow_ups.due_at",
    )?;
    let no_reply_yet = statement
        .query_map(params![now.timestamp().as_second()], |row| {
            Ok(NoReplyYet {
                message_id: row.get(0)?,
                conversation_id: row.get(1)?,
                recipients: row.get(2)?,
                subject: row.get(3)?,
                time_label: short_time_label(row.get(4)?, now),
            })
        })?
        .collect::<rusqlite::Result<Vec<_>>>()?;
    Ok(no_reply_yet)
}

/// Conversations in the inbox now (not put off) that match `condition`, which
/// can use `?2` for `since`.
fn read_rows(connection: &Connection, condition: &str, since: i64, now: &ZonedDateTime) -> Result<Vec<TodayRow>> {
    let mut statement = connection.prepare(&format!(
        "SELECT conversations.id, newest.sender_name, newest.subject, conversations.shown_at
         FROM conversations JOIN messages AS newest ON newest.id = conversations.newest_message_id
         WHERE conversations.is_in_inbox = 1 AND conversations.shown_at <= ?1 AND {NOT_FROM_A_BLOCKED_SENDER}
           AND {condition}
         ORDER BY conversations.shown_at DESC LIMIT ?3"
    ))?;
    let rows = statement
        .query_map(
            params![now.timestamp().as_second(), since, MOST_ROWS_PER_SECTION],
            |row| {
                Ok(TodayRow {
                    conversation_id: row.get(0)?,
                    title: row.get(1)?,
                    detail: row.get(2)?,
                    time_label: short_time_label(row.get(3)?, now),
                })
            },
        )?
        .collect::<rusqlite::Result<Vec<_>>>()?;
    Ok(rows)
}
