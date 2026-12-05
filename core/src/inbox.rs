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
    pub conversation_count: u32,
    pub unread_conversation_count: u32,
    pub first_row_number: u32,
    pub rows: Vec<InboxRow>,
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
}

/// Lists conversations, newest first. A conversation shows up when any of its
/// messages is in the inbox (or matches the search), unless all are in the trash.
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
    let matching_conversations = match search_query {
        None => "conversations.is_in_inbox = 1 AND ?1 IS NULL",
        Some(_) => {
            "conversations.id IN (
                SELECT conversation_id FROM messages WHERE id IN (
                    SELECT message_id FROM message_search WHERE message_search MATCH ?1))"
        }
    };

    let (conversation_count, unread_conversation_count) = connection.query_row(
        &format!(
            "SELECT count(*), coalesce(sum(unread_count > 0), 0) FROM conversations WHERE {matching_conversations}"
        ),
        params![search_query],
        |row| Ok((row.get(0)?, row.get(1)?)),
    )?;

    let mut statement = connection.prepare(&format!(
        "SELECT conversations.id, newest.sender_name, message_count, newest.subject, newest.preview,
                newest_received_at, unread_count, conversations.has_attachments,
                (SELECT color FROM accounts WHERE accounts.id = conversations.account_id)
         FROM conversations JOIN messages AS newest ON newest.id = conversations.newest_message_id
         WHERE {matching_conversations}
         ORDER BY newest_received_at DESC
         LIMIT ?2 OFFSET ?3"
    ))?;
    let mut rows = statement
        .query_map(params![search_query, row_count, first_row_number], |row| {
            let newest_received_at: i64 = row.get(5)?;
            Ok(InboxRow {
                conversation_id: row.get(0)?,
                sender_names: row.get(1)?,
                message_count: row.get(2)?,
                subject: row.get(3)?,
                preview: row.get(4)?,
                time_label: short_time_label(newest_received_at, now),
                day_section_label: day_section_label(newest_received_at, now),
                is_unread: row.get::<_, u32>(6)? > 0,
                has_attachments: row.get(7)?,
                account_color: row.get(8)?,
            })
        })?
        .collect::<rusqlite::Result<Vec<_>>>()?;
    for row in rows.iter_mut().filter(|row| row.message_count > 1) {
        row.sender_names = sender_names_of_conversation(connection, &row.conversation_id)?;
    }

    Ok(InboxScreen {
        title: title.to_owned(),
        conversation_count,
        unread_conversation_count,
        first_row_number,
        rows,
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
