use anyhow::Result;
use jiff::{ToSpan, ZonedDateTime};
use rusqlite::{Connection, OptionalExtension, params};
use serde::Serialize;
use ts_rs::TS;

use crate::brand_logos::LOGO_OF_VERIFIED_SENDER;
use crate::accounts::NOT_IN_AN_ARCHIVED_ACCOUNT;
use crate::bundles::{BUNDLE_OF_NEWEST, BundleCard, read_bundle_cards};
use crate::calendar::{ComingUpEvent, read_coming_up};
use crate::senders::{NOT_FROM_A_BLOCKED_SENDER, NewSender, read_new_senders};
use crate::time_labels::{later_label, local_time, long_date_label, short_time_label};

#[derive(Debug, Clone, PartialEq, Serialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct TodayScreen {
    /// "Good morning, Lorenzo"
    pub greeting: String,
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
    /// The to-do's id.
    pub id: String,
    pub title: String,
    /// A to-do with a time.
    pub is_reminder: bool,
    /// "To-do · from Anna Ferri" or "Reminder"
    pub detail: String,
    /// "Overdue", the reminder's time, or nothing.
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
    /// The brand logo of a verified sender.
    pub sender_logo: Option<String>,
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
        "newest.subject",
        one_week_ago,
        now,
    )?;
    to_read.retain(|row| !is_from_a_new_sender(row));

    // They answered something I wrote and I read it, or I finished a to-do made
    // from their email; either way I haven't written back since.
    let to_reply = read_rows(
        connection,
        &format!(
            "{BUNDLE_OF_NEWEST} IS NULL AND conversations.shown_at >= ?2
             AND lower(newest.sender_address) NOT IN (SELECT lower(email_address) FROM sender_addresses)
             AND ((conversations.unread_count = 0 AND EXISTS (
                     SELECT 1 FROM messages AS mine WHERE mine.conversation_id = conversations.id
                     AND lower(mine.sender_address) IN (SELECT lower(email_address) FROM sender_addresses)))
                  OR {FINISHED_TODO} IS NOT NULL)"
        ),
        &format!("coalesce({FINISHED_TODO}, newest.subject)"),
        one_week_ago,
        now,
    )?;

    to_read.retain(|row| {
        !to_reply
            .iter()
            .any(|reply| reply.conversation_id == row.conversation_id)
    });

    let two_days_ago = now.checked_sub(2.days())?.timestamp().as_second();
    let back_from_later = read_rows(
        connection,
        "conversations.later_until >= ?2",
        "newest.subject",
        two_days_ago,
        now,
    )?;

    let needs_you: Vec<TodaySection> = [
        ("To reply", to_reply),
        ("To read", to_read),
        ("Back from Later", back_from_later),
    ]
    .into_iter()
    .filter(|(_, rows)| !rows.is_empty())
    .map(|(title, rows)| TodaySection {
        title: title.to_owned(),
        rows,
    })
    .collect();

    let in_an_hour = now.checked_add(1.hour())?;
    let mut today = TodayScreen {
        greeting: greeting(connection, now)?,
        date_title: long_date_label(now),
        summary: String::new(),
        not_sent: read_not_sent_emails(connection)?,
        needs_you,
        no_reply_yet: read_no_reply_yet(connection, now.timestamp().as_second(), now)?,
        new_senders,
        todos_and_reminders: read_todos_and_reminders(connection, now)?,
        coming_up: read_coming_up(connection, now, 8)?,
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

/// Open to-dos due today or before, and those with a time before the end of today (reminders).
fn read_todos_and_reminders(connection: &Connection, now: &ZonedDateTime) -> Result<Vec<PlanRow>> {
    let today = now.date();
    let end_of_today = today.tomorrow()?.to_zoned_datetime(now.time_zone().clone())?;
    let mut statement = connection.prepare(
        "SELECT todos.id, todos.title, todos.due_on, todos.remind_at, messages.sender_name, messages.conversation_id
         FROM todos LEFT JOIN messages ON messages.id = todos.from_message_id
         WHERE (todos.due_on <= ?1 OR todos.remind_at < ?2) AND todos.done_at IS NULL AND todos.deleted_at IS NULL
         ORDER BY todos.remind_at IS NOT NULL, todos.due_on, todos.remind_at, todos.created_at",
    )?;
    let rows = statement
        .query_map(
            params![today.to_string(), end_of_today.timestamp().as_second()],
            |row| {
                let due_on: Option<String> = row.get(2)?;
                let remind_at: Option<i64> = row.get(3)?;
                let sender_name: Option<String> = row.get(4)?;
                let reminder_day = remind_at.map(|at| local_time(at, now).date());
                let is_overdue = match reminder_day {
                    Some(day) => day < today,
                    None => due_on.is_some_and(|day| day < today.to_string()),
                };
                let kind = if remind_at.is_some() { "Reminder" } else { "To-do" };
                Ok(PlanRow {
                    id: row.get(0)?,
                    title: row.get(1)?,
                    is_reminder: remind_at.is_some(),
                    detail: match sender_name {
                        Some(sender_name) => format!("{kind} · from {sender_name}"),
                        None => kind.to_owned(),
                    },
                    time_label: match remind_at {
                        _ if is_overdue => "Overdue".to_owned(),
                        Some(at) => local_time(at, now).strftime("%H:%M").to_string(),
                        None => String::new(),
                    },
                    is_overdue,
                    conversation_id: row.get(5)?,
                })
            },
        )?
        .collect::<rusqlite::Result<Vec<_>>>()?;
    Ok(rows)
}

/// "Good morning, Lorenzo", with the first name the person sends mail as.
fn greeting(connection: &Connection, now: &ZonedDateTime) -> Result<String> {
    let part_of_day = match now.hour() {
        5..=11 => "Good morning",
        12..=17 => "Good afternoon",
        _ => "Good evening",
    };
    let name: Option<String> = connection
        .query_row(
            "SELECT display_name FROM sender_addresses WHERE display_name != '' ORDER BY rowid LIMIT 1",
            [],
            |row| row.get(0),
        )
        .optional()?;
    Ok(match name.as_deref().and_then(|name| name.split_whitespace().next()) {
        Some(first_name) => format!("{part_of_day}, {first_name}"),
        None => part_of_day.to_owned(),
    })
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
/// Sent emails nobody replied to, that asked for a reminder due before `due_before`.
pub(crate) fn read_no_reply_yet(connection: &Connection, due_before: i64, now: &ZonedDateTime) -> Result<Vec<NoReplyYet>> {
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
        .query_map(params![due_before], |row| {
            Ok(NoReplyYet {
                message_id: row.get(0)?,
                conversation_id: row.get(1)?,
                recipients: row.get(2)?,
                subject: crate::subject::shown_subject(&row.get::<_, String>(3)?),
                time_label: short_time_label(row.get(4)?, now),
            })
        })?
        .collect::<rusqlite::Result<Vec<_>>>()?;
    Ok(no_reply_yet)
}

/// Conversations in the inbox now (not put off) that match `condition`, which
/// can use `?2` for `since`.
/// "Finished: <title>" for the newest to-do made from the conversation and
/// done since ?2, when no email of mine followed it.
const FINISHED_TODO: &str = "
    (SELECT 'Finished: ' || todos.title FROM todos JOIN messages AS made_from ON made_from.id = todos.from_message_id
     WHERE made_from.conversation_id = conversations.id AND todos.note_id IS NULL AND todos.deleted_at IS NULL
       AND todos.done_at >= ?2
       AND NOT EXISTS (SELECT 1 FROM messages AS mine WHERE mine.conversation_id = conversations.id
                       AND mine.received_at >= todos.done_at - 300
                       AND lower(mine.sender_address) IN (SELECT lower(email_address) FROM sender_addresses))
     ORDER BY todos.done_at DESC LIMIT 1)";

/// Inbox conversations matching `condition`, newest first: who wrote, and `detail` (an SQL expression).
fn read_rows(
    connection: &Connection,
    condition: &str,
    detail: &str,
    since: i64,
    now: &ZonedDateTime,
) -> Result<Vec<TodayRow>> {
    let mut statement = connection.prepare(&format!(
        "SELECT conversations.id, newest.sender_name, {detail}, conversations.shown_at, {LOGO_OF_VERIFIED_SENDER}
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
                    sender_logo: row.get(4)?,
                })
            },
        )?
        .collect::<rusqlite::Result<Vec<_>>>()?;
    Ok(rows)
}
