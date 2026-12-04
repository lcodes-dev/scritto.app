use std::fs;
use std::path::Path;

use anyhow::{Context, Result};
use mail_parser::{AddressList, MessageParser};
use rusqlite::{Connection, params};
use ulid::Ulid;

pub struct NewMessage<'a> {
    pub account_id: &'a str,
    pub mailbox: &'a str,
    pub raw_message: &'a [u8],
    pub is_read: bool,
}

/// Keeps the raw message as a file in the vault (so it survives the server
/// deleting it), then indexes it for lists and search.
pub fn save_new_message(connection: &Connection, vault_folder: &Path, message: NewMessage) -> Result<String> {
    let parsed = MessageParser::default()
        .parse(message.raw_message)
        .context("the message could not be parsed")?;

    let message_id = Ulid::generate().to_string();
    let raw_message_file = format!("{}/{message_id}.eml", message.account_id);
    let raw_message_path = vault_folder.join(&raw_message_file);
    fs::create_dir_all(raw_message_path.parent().unwrap())?;
    fs::write(&raw_message_path, message.raw_message)?;

    let (sender_name, sender_address) = first_name_and_address(parsed.from());
    let recipients = all_names(parsed.to());
    let subject = parsed.subject().unwrap_or("(no subject)").trim().to_owned();
    let body_text = parsed.body_text(0).map(|text| text.into_owned()).unwrap_or_default();
    let preview = preview_of(&body_text);
    let received_at = parsed.date().map(|date| date.to_timestamp()).unwrap_or_default();
    let has_attachments = parsed.has_attachments();

    connection.execute(
        "INSERT INTO messages (id, account_id, mailbox, sender_name, sender_address, recipients, subject,
                               preview, received_at, is_read, has_attachments, raw_message_file)
         VALUES (?1, ?2, ?3, ?4, ?5, ?6, ?7, ?8, ?9, ?10, ?11, ?12)",
        params![
            message_id,
            message.account_id,
            message.mailbox,
            sender_name,
            sender_address,
            recipients,
            subject,
            preview,
            received_at,
            message.is_read,
            has_attachments,
            raw_message_file
        ],
    )?;
    connection.execute(
        "INSERT INTO message_search (message_id, sender, subject, body_text) VALUES (?1, ?2, ?3, ?4)",
        params![
            message_id,
            format!("{sender_name} {sender_address}"),
            subject,
            body_text
        ],
    )?;
    Ok(message_id)
}

fn first_name_and_address(addresses: Option<AddressList>) -> (String, String) {
    let Some(first) = addresses.and_then(|addresses| addresses.first()) else {
        return ("Unknown sender".to_owned(), String::new());
    };
    let email_address = first.address().unwrap_or_default().to_owned();
    let name = match first.name() {
        Some(name) if !name.trim().is_empty() => name.trim().to_owned(),
        _ => email_address.split('@').next().unwrap_or_default().to_owned(),
    };
    (name, email_address)
}

fn all_names(addresses: Option<AddressList>) -> String {
    let Some(addresses) = addresses else {
        return String::new();
    };
    addresses
        .mailboxes()
        .map(|person| person.name().or(person.address()).unwrap_or_default().to_owned())
        .collect::<Vec<_>>()
        .join(", ")
}

fn preview_of(body_text: &str) -> String {
    let collapsed = body_text
        .lines()
        .filter(|line| !line.trim_start().starts_with('>'))
        .flat_map(str::split_whitespace)
        .collect::<Vec<_>>()
        .join(" ");
    collapsed.chars().take(200).collect()
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn preview_skips_quoted_lines_and_collapses_spaces() {
        assert_eq!(
            preview_of("Hi Anna,\n\n  sounds   good.\n> old reply\nLorenzo"),
            "Hi Anna, sounds good. Lorenzo"
        );
    }
}
