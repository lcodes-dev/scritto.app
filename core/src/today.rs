use anyhow::Result;
use jiff::{ToSpan, ZonedDateTime};
use rusqlite::{Connection, params};
use serde::Serialize;
use ts_rs::TS;

use crate::accounts::NOT_IN_AN_ARCHIVED_ACCOUNT;
use crate::bundles::{BUNDLE_OF_NEWEST, BundleCard, read_bundle_cards};
use crate::calendar::{ComingUpEvent, read_coming_up};
use crate::senders::{NOT_FROM_A_BLOCKED_SENDER, NewSender, read_new_senders};
use crate::time_labels::{day_label, later_label, local_time, long_date_label, short_time_label};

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
    /// To-dos due today or before, and today's reminders.
    pub todos_and_reminders: Vec<PlanRow>,
    pub coming_up: Vec<ComingUpEvent>,
    /// Newsletters and notifications, kept out of the sections above.
    pub bundles: Vec<BundleCard>,
    /// Where "Tomorrow" moves a to-do: 2026-12-04.
    pub tomorrow: String,
    /// Where "In 1 hour" moves a reminder.
    #[ts(type = "number")]
    pub in_an_hour: i64,
    pub in_an_hour_label: String,
}

#[derive(Debug, Clone, PartialEq, Serialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct PlanRow {
    pub is_todo: bool,
    /// The to-do's or the reminder's id.
    pub id: String,
    pub title: String,
    /// "To-do, from Anna Ferri" or "Reminder"
    pub detail: String,
    /// "Overdue", "Today" or the reminder's time.
    pub time_label: String,
    pub is_overdue: bool,
    pub conversation_id: Option<String>,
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
        &format!("conversations.unread_count > 0 AND conversations.shown_at >= ?2 AND {BUNDLE_OF_NEWEST} IS NULL"),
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

    let in_an_hour = now.checked_add(1.hour())?;
    let mut today = TodayScreen {
        date_title: long_date_label(now),
        summary: String::new(),
        not_sent: read_not_sent_emails(connection)?,
        needs_you,
        no_reply_yet: read_no_reply_yet(connection, now)?,
        new_senders,
        todos_and_reminders: read_todos_and_reminders(connection, now)?,
        coming_up: read_coming_up(connection, now, 4)?,
        bundles: read_bundle_cards(connection, now)?,
        tomorrow: now.date().tomorrow()?.to_string(),
        in_an_hour: in_an_hour.timestamp().as_second(),
        in_an_hour_label: later_label(&in_an_hour, now),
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
            + self.todos_and_reminders.len()
    }
}

/// Open to-dos due today or before, then reminders due by the end of today.
fn read_todos_and_reminders(connection: &Connection, now: &ZonedDateTime) -> Result<Vec<PlanRow>> {
    let today = now.date();
    let mut statement = connection.prepare(
        "SELECT todos.id, todos.title, todos.due_on, messages.sender_name, messages.conversation_id
         FROM todos LEFT JOIN messages ON messages.id = todos.from_message_id
         WHERE todos.due_on <= ?1 AND todos.done_at IS NULL AND todos.deleted_at IS NULL
         ORDER BY todos.due_on, todos.created_at",
    )?;
    let mut rows = statement
        .query_map(params![today.to_string()], |row| {
            let due_on: String = row.get(2)?;
            let sender_name: Option<String> = row.get(3)?;
            let is_overdue = due_on < today.to_string();
            Ok(PlanRow {
                is_todo: true,
                id: row.get(0)?,
                title: row.get(1)?,
                detail: match sender_name {
                    Some(sender_name) => format!("To-do, from {sender_name}"),
                    None => "To-do".to_owned(),
                },
                time_label: if is_overdue { "Overdue" } else { "Today" }.to_owned(),
                is_overdue,
                conversation_id: row.get(4)?,
            })
        })?
        .collect::<rusqlite::Result<Vec<_>>>()?;

    let end_of_today = today.tomorrow()?.to_zoned_datetime(now.time_zone().clone())?;
    let mut statement = connection.prepare(
        "SELECT reminders.id, reminders.title, reminders.remind_at, messages.sender_name, messages.conversation_id
         FROM reminders LEFT JOIN messages ON messages.id = reminders.from_message_id
         WHERE reminders.remind_at < ?1 AND reminders.done_at IS NULL
         ORDER BY reminders.remind_at",
    )?;
    let reminders = statement.query_map(params![end_of_today.timestamp().as_second()], |row| {
        let remind_at: i64 = row.get(2)?;
        let sender_name: Option<String> = row.get(3)?;
        let moment = local_time(remind_at, now);
        Ok(PlanRow {
            is_todo: false,
            id: row.get(0)?,
            title: row.get(1)?,
            detail: match sender_name {
                Some(sender_name) => format!("Reminder, from {sender_name}"),
                None => "Reminder".to_owned(),
            },
            time_label: if moment.date() == today {
                moment.strftime("%H:%M").to_string()
            } else {
                day_label(moment.date(), today)
            },
            is_overdue: moment.date() < today,
            conversation_id: row.get(4)?,
        })
    })?;
    for reminder in reminders {
        rows.push(reminder?);
    }
    Ok(rows)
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
           AND {NOT_IN_AN_ARCHIVED_ACCOUNT} AND {condition}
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
