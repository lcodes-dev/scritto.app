use std::fs;
use std::path::Path;

use anyhow::{Context, Result};
use jiff::ZonedDateTime;
use mail_parser::MessageParser;
use rusqlite::{Connection, OptionalExtension, params};
use serde::Serialize;
use ts_rs::TS;

use crate::html_mail::{make_html_safe_to_show, plain_text_as_html};
use crate::time_labels::full_time_label;

#[derive(Debug, Clone, PartialEq, Serialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct MessageScreen {
    pub message_id: String,
    pub account_name: String,
    pub account_color: String,
    pub subject: String,
    pub sender_name: String,
    pub sender_address: String,
    pub recipients: String,
    pub date_label: String,
    pub is_unread: bool,
    pub is_in_inbox: bool,
    pub body_html: String,
    pub attachment_names: Vec<String>,
}

pub fn read_message_screen(
    connection: &Connection,
    vault_folder: &Path,
    message_id: &str,
    now: &ZonedDateTime,
) -> Result<Option<MessageScreen>> {
    let stored = connection
        .query_row(
            "SELECT accounts.display_name, accounts.color, subject, sender_name, sender_address, recipients,
                    received_at, is_read, mailbox, raw_message_file
             FROM messages JOIN accounts ON accounts.id = messages.account_id
             WHERE messages.id = ?1",
            params![message_id],
            |row| {
                let screen = MessageScreen {
                    message_id: message_id.to_owned(),
                    account_name: row.get(0)?,
                    account_color: row.get(1)?,
                    subject: row.get(2)?,
                    sender_name: row.get(3)?,
                    sender_address: row.get(4)?,
                    recipients: row.get(5)?,
                    date_label: full_time_label(row.get(6)?, now),
                    is_unread: !row.get::<_, bool>(7)?,
                    is_in_inbox: row.get::<_, String>(8)? == "inbox",
                    body_html: String::new(),
                    attachment_names: Vec::new(),
                };
                let raw_message_file: String = row.get(9)?;
                Ok((screen, raw_message_file))
            },
        )
        .optional()?;
    let Some((mut screen, raw_message_file)) = stored else {
        return Ok(None);
    };

    let raw_message = fs::read(vault_folder.join(&raw_message_file))
        .with_context(|| format!("reading the saved copy of message {message_id}"))?;
    let parsed = MessageParser::default()
        .parse(&raw_message)
        .context("the saved message could not be parsed")?;

    let has_html_body = parsed.html_body().any(|part| part.is_content_type("text", "html"));
    screen.body_html = if has_html_body {
        make_html_safe_to_show(&parsed.body_html(0).unwrap_or_default())
    } else {
        plain_text_as_html(&parsed.body_text(0).unwrap_or_default())
    };
    screen.attachment_names = parsed
        .attachments()
        .map(|attachment| attachment.attachment_name().unwrap_or("attachment").to_owned())
        .collect();
    Ok(Some(screen))
}
