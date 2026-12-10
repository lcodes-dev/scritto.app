use anyhow::Result;
use jiff::civil::Date;
use jiff::{ToSpan, ZonedDateTime};
use rusqlite::types::Value;
use rusqlite::{Connection, OptionalExtension, params, params_from_iter};
use serde::{Deserialize, Serialize};
use ts_rs::TS;

use crate::accounts::NOT_IN_AN_ARCHIVED_ACCOUNT;
use crate::brand_logos::LOGO_OF_VERIFIED_SENDER;
use crate::bundles::{BUNDLE_OF_NEWEST, BundleCard, bundle_name, read_bundle_cards};
use crate::senders::{NOT_FROM_A_BLOCKED_SENDER, NewSender, from_a_new_sender, read_new_senders};
use crate::settings;
use crate::time_labels::{day_section_label, later_label, local_time, short_time_label};

#[derive(Debug, Clone, Copy, Default, PartialEq, Serialize, Deserialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub enum InboxView {
    #[default]
    Inbox,
    /// Conversations put off until later, soonest first.
    Later,
    /// All the mail (but the trash and spam) of the account in `account_id`,
    /// or of every account, newest first, by year: also what was archived
    /// and what an archived account kept.
    ArchivedAccount,
}

/// What the list shows. The filter chips narrow it down.
#[derive(Debug, Clone, Default, PartialEq, Serialize, Deserialize, TS)]
#[serde(rename_all = "camelCase", default)]
#[ts(export)]
pub struct InboxFilters {
    pub view: InboxView,
    /// Searches all mail but the trash.
    pub search_text: String,
    pub only_unread: bool,
    pub only_with_attachments: bool,
    pub account_id: Option<String>,
    /// Conversations with mail from or to any of these addresses.
    pub people: Vec<String>,
    pub year: Option<i16>,
    /// 1 to 12, with `year`.
    pub month: Option<i8>,
    /// Only the inbox's mail in this bundle; without it the inbox leaves bundled mail out.
    pub bundle: Option<String>,
}

#[derive(Debug, Clone, PartialEq, Serialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct InboxScreen {
    pub title: String,
    pub conversation_count: u32,
    pub unread_conversation_count: u32,
    pub first_row_number: u32,
    pub rows: Vec<InboxRow>,
    /// Shown above the inbox's own mail, which leaves their mail out.
    pub new_senders: Vec<NewSender>,
    /// Shown below the inbox's own mail.
    pub bundles: Vec<BundleCard>,
}

#[derive(Debug, Clone, PartialEq, Serialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct InboxRow {
    pub conversation_id: String,
    /// "Anna", or "Anna, Me" when several people wrote.
    pub sender_names: String,
    pub message_count: u32,
    pub subject: String,
    pub preview: String,
    pub time_label: String,
    pub day_section_label: String,
    pub is_unread: bool,
    pub has_attachments: bool,
    pub account_color: String,
    /// The brand logo of a verified sender.
    pub sender_logo: Option<String>,
}

/// Lists conversations, newest first. A conversation shows up when any of its
/// messages is in the inbox (or matches the search), unless all are in the
/// trash, it is put off until later, or it comes from a blocked sender.
pub fn read_inbox_screen(
    connection: &Connection,
    filters: &InboxFilters,
    first_row_number: u32,
    row_count: u32,
    now: &ZonedDateTime,
) -> Result<InboxScreen> {
    let search_query = full_text_search_query(&filters.search_text);
    // Picking a year or a person looks through all mail, not only what is still in the inbox.
    let searches_all_mail = search_query.is_none()
        && filters.view == InboxView::Inbox
        && filters.bundle.is_none()
        && (filters.year.is_some() || !filters.people.is_empty());
    let is_whole_inbox =
        search_query.is_none() && filters.view == InboxView::Inbox && filters.bundle.is_none() && !searches_all_mail;
    let now_in_seconds = now.timestamp().as_second();
    let mut conditions = vec![NOT_FROM_A_BLOCKED_SENDER.to_owned()];
    let mut values: Vec<Value> = Vec::new();
    let mut add_condition = |condition: &str, condition_values: Vec<Value>| {
        conditions.push(condition.to_owned());
        values.extend(condition_values);
    };

    let (title, order) = match (&search_query, filters.view) {
        (Some(search_query), _) => {
            add_condition(
                "conversations.id IN (SELECT conversation_id FROM messages WHERE id IN (
                     SELECT message_id FROM message_search WHERE message_search MATCH ?))",
                vec![Value::Text(search_query.clone())],
            );
            ("Search".to_owned(), "conversations.shown_at DESC")
        }
        (None, InboxView::Inbox) if searches_all_mail => {
            add_condition(
                &format!(
                    "EXISTS (SELECT 1 FROM messages WHERE conversation_id = conversations.id
                                 AND mailbox NOT IN ('trash', 'spam'))
                     AND {NOT_IN_AN_ARCHIVED_ACCOUNT}"
                ),
                vec![],
            );
            ("All mail".to_owned(), "conversations.newest_received_at DESC")
        }
        (None, InboxView::Inbox) => {
            add_condition(
                &format!(
                    "conversations.is_in_inbox = 1 AND conversations.shown_at <= ? AND {NOT_IN_AN_ARCHIVED_ACCOUNT}"
                ),
                vec![now_in_seconds.into()],
            );
            match &filters.bundle {
                Some(bundle) => {
                    add_condition(&format!("{BUNDLE_OF_NEWEST} = ?"), vec![Value::Text(bundle.clone())]);
                    (bundle_name(bundle).to_owned(), "conversations.shown_at DESC")
                }
                None => {
                    add_condition(&format!("{BUNDLE_OF_NEWEST} IS NULL"), vec![]);
                    ("Inbox".to_owned(), "conversations.shown_at DESC")
                }
            }
        }
        (None, InboxView::Later) => {
            add_condition(
                &format!(
                    "conversations.is_in_inbox = 1 AND conversations.later_until > ? AND {NOT_IN_AN_ARCHIVED_ACCOUNT}"
                ),
                vec![now_in_seconds.into()],
            );
            ("Later".to_owned(), "conversations.later_until")
        }
        (None, InboxView::ArchivedAccount) => {
            add_condition(
                "EXISTS (SELECT 1 FROM messages WHERE conversation_id = conversations.id
                             AND mailbox NOT IN ('trash', 'spam'))",
                vec![],
            );
            let archived_account_name = connection
                .query_row(
                    "SELECT display_name FROM accounts WHERE id = ?1 AND archived_at IS NOT NULL",
                    params![filters.account_id],
                    |row| row.get::<_, String>(0),
                )
                .optional()?;
            let title = archived_account_name.unwrap_or_else(|| "All mail".to_owned());
            (title, "conversations.newest_received_at DESC")
        }
    };
    if let Some(account_id) = &filters.account_id {
        add_condition("conversations.account_id = ?", vec![Value::Text(account_id.clone())]);
    }
    if !filters.people.is_empty() {
        let mut matches_someone = Vec::new();
        let mut values = Vec::new();
        for person in &filters.people {
            let person = person.to_lowercase();
            matches_someone.push("sender_address = ? OR instr(recipient_addresses, ?)");
            values.push(Value::Text(person.clone()));
            values.push(Value::Text(format!(" {person} ")));
        }
        add_condition(
            &format!(
                "conversations.id IN (SELECT conversation_id FROM messages WHERE {})",
                matches_someone.join(" OR ")
            ),
            values,
        );
    }
    if let Some((start, end)) = date_range(filters.year, filters.month, now) {
        add_condition(
            "conversations.newest_received_at >= ? AND conversations.newest_received_at < ?",
            vec![start.into(), end.into()],
        );
    }
    if filters.only_unread {
        add_condition("conversations.unread_count > 0", vec![]);
    }
    if filters.only_with_attachments {
        add_condition("conversations.has_attachments", vec![]);
    }
    if is_whole_inbox && settings::is_on(connection, "hold_new_senders")? {
        add_condition(&format!("NOT ({})", from_a_new_sender(now)?), vec![]);
    }

    let from_and_where = format!(
        "FROM conversations JOIN messages AS newest ON newest.id = conversations.newest_message_id
         WHERE {}",
        conditions.join(" AND ")
    );
    let (conversation_count, unread_conversation_count) = connection.query_row(
        &format!("SELECT count(*), coalesce(sum(unread_count > 0), 0) {from_and_where}"),
        params_from_iter(&values),
        |row| Ok((row.get(0)?, row.get(1)?)),
    )?;

    let mut statement = connection.prepare(&format!(
        "SELECT conversations.id, newest.sender_name, message_count, newest.subject, newest.preview,
                conversations.shown_at, unread_count, conversations.has_attachments,
                (SELECT color FROM accounts WHERE accounts.id = conversations.account_id), conversations.later_until,
                {LOGO_OF_VERIFIED_SENDER}
         {from_and_where}
         ORDER BY {order}
         LIMIT {row_count} OFFSET {first_row_number}"
    ))?;
    let mut rows = statement
        .query_map(params_from_iter(&values), |row| {
            let shown_at: i64 = row.get(5)?;
            let later_until: Option<i64> = row.get(9)?;
            let time_label = match later_until {
                Some(later_until) if later_until > now_in_seconds => later_label(&local_time(later_until, now), now),
                _ => short_time_label(shown_at, now),
            };
            Ok(InboxRow {
                conversation_id: row.get(0)?,
                sender_names: row.get(1)?,
                message_count: row.get(2)?,
                subject: crate::subject::shown_subject(&row.get::<_, String>(3)?),
                preview: row.get(4)?,
                time_label,
                day_section_label: match filters.view {
                    InboxView::Later => "Coming back".to_owned(),
                    InboxView::Inbox => day_section_label(shown_at, now),
                    InboxView::ArchivedAccount => local_time(shown_at, now).year().to_string(),
                },
                is_unread: row.get::<_, u32>(6)? > 0,
                has_attachments: row.get(7)?,
                account_color: row.get(8)?,
                sender_logo: row.get(10)?,
            })
        })?
        .collect::<rusqlite::Result<Vec<_>>>()?;
    for row in rows.iter_mut().filter(|row| row.message_count > 1) {
        row.sender_names = sender_names_of_conversation(connection, &row.conversation_id)?;
    }

    let (new_senders, bundles) = if is_whole_inbox {
        (read_new_senders(connection, now)?, read_bundle_cards(connection, now)?)
    } else {
        (Vec::new(), Vec::new())
    };
    Ok(InboxScreen {
        title,
        conversation_count,
        unread_conversation_count,
        first_row_number,
        rows,
        new_senders,
        bundles,
    })
}

fn sender_names_of_conversation(connection: &Connection, conversation_id: &str) -> Result<String> {
    let mut statement = connection.prepare_cached(
        "SELECT CASE WHEN sender_address = accounts.email_address THEN 'Me' ELSE sender_name END AS name
         FROM messages JOIN accounts ON accounts.id = messages.account_id
         WHERE conversation_id = ?1 AND mailbox != 'trash'
         GROUP BY name ORDER BY min(received_at)",
    )?;
    let names = statement
        .query_map(params![conversation_id], |row| row.get::<_, String>(0))?
        .collect::<rusqlite::Result<Vec<_>>>()?;
    if let [only_name] = names.as_slice() {
        return Ok(only_name.clone());
    }
    let first_names: Vec<&str> = names.iter().filter_map(|name| name.split_whitespace().next()).collect();
    Ok(first_names.join(", "))
}

/// The years and people the filter chips offer; the accounts are the sidebar's.
#[derive(Debug, Clone, PartialEq, Serialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct FilterChoices {
    /// Newest first.
    pub years: Vec<i16>,
    /// People matching the typed name or address, those with most mail first.
    pub people: Vec<FilterPerson>,
}

#[derive(Debug, Clone, PartialEq, Serialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct FilterPerson {
    pub name: String,
    pub email_address: String,
}

const MOST_PEOPLE_TO_CHOOSE_FROM: u32 = 8;

pub fn read_filter_choices(connection: &Connection, typed_person: &str, now: &ZonedDateTime) -> Result<FilterChoices> {
    // Only years that have mail; a message without a usable date (1970) doesn't count.
    let utc_offset = now.offset().seconds();
    let mut statement = connection.prepare_cached(
        "SELECT DISTINCT CAST(strftime('%Y', received_at + ?1, 'unixepoch') AS INTEGER) AS year
         FROM messages WHERE received_at > 0 AND mailbox NOT IN ('trash', 'spam')
         ORDER BY year DESC",
    )?;
    let years = statement
        .query_map(params![utc_offset], |row| row.get::<_, i16>(0))?
        .collect::<rusqlite::Result<Vec<_>>>()?;
    drop(statement);

    let mut statement = connection.prepare(
        "SELECT sender_name, sender_address FROM messages
         WHERE sender_address != '' AND (sender_name LIKE ?1 OR sender_address LIKE ?1)
         GROUP BY sender_address ORDER BY count(*) DESC LIMIT ?2",
    )?;
    let people = statement
        .query_map(
            params![format!("%{}%", typed_person.trim()), MOST_PEOPLE_TO_CHOOSE_FROM],
            |row| {
                Ok(FilterPerson {
                    name: row.get(0)?,
                    email_address: row.get(1)?,
                })
            },
        )?
        .collect::<rusqlite::Result<Vec<_>>>()?;
    Ok(FilterChoices { years, people })
}

/// The start and end (Unix seconds) of a year, or of one month in it.
fn date_range(year: Option<i16>, month: Option<i8>, now: &ZonedDateTime) -> Option<(i64, i64)> {
    let year = year?;
    let (first_day, after_last_day) = match month {
        Some(month) => {
            let first_day = Date::new(year, month, 1).ok()?;
            (first_day, first_day.checked_add(1.month()).ok()?)
        }
        None => (Date::new(year, 1, 1).ok()?, Date::new(year + 1, 1, 1).ok()?),
    };
    let start_of = |day: Date| {
        day.to_zoned_datetime(now.time_zone().clone())
            .ok()
            .map(|day| day.timestamp().as_second())
    };
    Some((start_of(first_day)?, start_of(after_last_day)?))
}

/// Every typed word must appear, as a word or the start of one: "ann quot"
/// finds "Anna" and "quote".
fn full_text_search_query(search_text: &str) -> Option<String> {
    let words: Vec<String> = search_text
        .split_whitespace()
        .map(|word| word.replace('"', ""))
        .filter(|word| !word.is_empty())
        .map(|word| format!("\"{word}\"*"))
        .collect();
    (!words.is_empty()).then(|| words.join(" "))
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn typed_words_become_prefix_searches() {
        assert_eq!(
            full_text_search_query("  ann quot "),
            Some("\"ann\"* \"quot\"*".to_owned())
        );
        assert_eq!(
            full_text_search_query("say \"hi\""),
            Some("\"say\"* \"hi\"*".to_owned())
        );
        assert_eq!(full_text_search_query("   "), None);
    }
}
