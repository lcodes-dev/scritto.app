use anyhow::Result;
use jiff::ZonedDateTime;
use rusqlite::{Connection, params};
use serde::{Deserialize, Serialize};
use ts_rs::TS;

use crate::time_labels::{day_section_label, short_time_label};

#[derive(Debug, Clone, Default, PartialEq, Serialize, Deserialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct InboxFilters {
    pub search_text: String,
}

#[derive(Debug, Clone, PartialEq, Serialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct InboxScreen {
    pub title: String,
    pub total_message_count: u32,
    pub unread_message_count: u32,
    pub first_row_number: u32,
    pub rows: Vec<InboxRow>,
}

#[derive(Debug, Clone, PartialEq, Serialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct InboxRow {
    pub message_id: String,
    pub sender_name: String,
    pub subject: String,
    pub preview: String,
    pub time_label: String,
    pub day_section_label: String,
    pub is_unread: bool,
    pub has_attachments: bool,
    pub account_color: String,
}

pub fn read_inbox_screen(
    connection: &Connection,
    filters: &InboxFilters,
    first_row_number: u32,
    row_count: u32,
    now: &ZonedDateTime,
) -> Result<InboxScreen> {
    let search_query = full_text_search_query(&filters.search_text);
    let title = if search_query.is_some() { "Search" } else { "Inbox" };

    // ?1 is the search query, which is null (and unused) for the inbox itself.
    let matching_messages = match search_query {
        None => "FROM messages WHERE messages.mailbox = 'inbox' AND ?1 IS NULL",
        Some(_) => {
            "FROM messages WHERE messages.mailbox != 'trash'
               AND messages.id IN (SELECT message_id FROM message_search WHERE message_search MATCH ?1)"
        }
    };

    let (total_message_count, unread_message_count) = connection.query_row(
        &format!("SELECT count(*), coalesce(sum(NOT messages.is_read), 0) {matching_messages}"),
        params![search_query],
        |row| Ok((row.get(0)?, row.get(1)?)),
    )?;

    let mut statement = connection.prepare(&format!(
        "SELECT messages.id, sender_name, subject, preview, received_at, is_read, has_attachments,
                (SELECT color FROM accounts WHERE accounts.id = messages.account_id)
         {matching_messages}
         ORDER BY received_at DESC
         LIMIT ?2 OFFSET ?3"
    ))?;
    let rows = statement
        .query_map(params![search_query, row_count, first_row_number], |row| {
            let received_at: i64 = row.get(4)?;
            Ok(InboxRow {
                message_id: row.get(0)?,
                sender_name: row.get(1)?,
                subject: row.get(2)?,
                preview: row.get(3)?,
                time_label: short_time_label(received_at, now),
                day_section_label: day_section_label(received_at, now),
                is_unread: !row.get::<_, bool>(5)?,
                has_attachments: row.get(6)?,
                account_color: row.get(7)?,
            })
        })?
        .collect::<rusqlite::Result<Vec<_>>>()?;

    Ok(InboxScreen {
        title: title.to_owned(),
        total_message_count,
        unread_message_count,
        first_row_number,
        rows,
    })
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
