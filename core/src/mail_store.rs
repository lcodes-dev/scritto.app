use std::fs;
use std::path::Path;

use anyhow::{Context, Result};
use mail_parser::{AddressList, Message, MessageParser};
use rusqlite::{Connection, OptionalExtension, params};
use ulid::Ulid;

use crate::bundles::guess_bundle;
use crate::invitations::save_invitations;
use crate::remote_images::has_remote_images;
use crate::rules::run_rules_on_new_message;

pub struct NewMessage<'a> {
    pub account_id: &'a str,
    pub mailbox: &'a str,
    pub server_folder: Option<&'a str>,
    pub server_uid: Option<u32>,
    pub raw_message: &'a [u8],
    pub is_read: bool,
}

/// Keeps the raw message as a file in the vault (so it survives the server
/// deleting it), then indexes it for lists, conversations and search.
pub fn save_new_message(connection: &Connection, vault_folder: &Path, message: NewMessage) -> Result<String> {
    let parsed = MessageParser::default()
        .parse(message.raw_message)
        .context("the message could not be parsed")?;

    let message_id = Ulid::generate().to_string();
    let raw_message_file = format!("{}/{message_id}.eml", message.account_id);
    let raw_message_path = vault_folder.join(&raw_message_file);
    fs::create_dir_all(raw_message_path.parent().unwrap())?;
    fs::write(&raw_message_path, message.raw_message)?;

    let message_id_header = parsed.message_id().unwrap_or_default().to_owned();
    let replied_to_message_ids = replied_to_message_ids(&parsed);
    let conversation_id = join_conversation(
        connection,
        message.account_id,
        &message_id_header,
        &replied_to_message_ids,
    )?;
    let (sender_name, sender_address) = first_name_and_address(parsed.from());
    let subject = parsed.subject().unwrap_or("(no subject)").trim().to_owned();
    let body_text = parsed.body_text(0).map(|text| text.into_owned()).unwrap_or_default();
    let body_html = parsed.body_html(0).map(|html| html.into_owned()).unwrap_or_default();

    let recipient_addresses = all_addresses([parsed.to(), parsed.cc(), parsed.bcc()]);
    if message.mailbox == "inbox" {
        // New mail in a conversation put off until later brings it back now.
        connection.execute(
            "UPDATE messages SET later_until = NULL WHERE conversation_id = ?1 AND later_until IS NOT NULL",
            params![conversation_id],
        )?;
    }
    if message.mailbox == "sent" {
        for address in recipient_addresses.split_whitespace() {
            connection.execute(
                "INSERT OR IGNORE INTO people_i_wrote_to (email_address) VALUES (?1)",
                params![address],
            )?;
        }
    }

    connection.execute(
        "INSERT INTO messages (id, account_id, conversation_id, mailbox, server_folder, server_uid, message_id_header,
                               replied_to_message_ids, sender_name, sender_address, recipients, recipient_addresses,
                               subject, preview, received_at, is_read, has_attachments, has_remote_images,
                               raw_message_file, bundle_guess, sender_is_verified)
         VALUES (?1, ?2, ?3, ?4, ?5, ?6, ?7, ?8, ?9, ?10, ?11, ?12, ?13, ?14, ?15, ?16, ?17, ?18, ?19, ?20, ?21)",
        params![
            message_id,
            message.account_id,
            conversation_id,
            message.mailbox,
            message.server_folder,
            message.server_uid,
            message_id_header,
            replied_to_message_ids.join(" "),
            sender_name,
            sender_address,
            all_names(parsed.to()),
            recipient_addresses,
            subject,
            preview_of(&body_text),
            parsed.date().map(|date| date.to_timestamp()).unwrap_or_default(),
            message.is_read,
            parsed.has_attachments(),
            has_remote_images(&body_html),
            raw_message_file,
            guess_bundle(&parsed, &sender_address),
            crate::brand_logos::sender_passed_dmarc(&parsed)
        ],
    )?;
    if message.mailbox == "inbox" {
        save_invitations(connection, &message_id, &parsed)?;
        run_rules_on_new_message(connection, &message_id)?;
    }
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

/// The saved message with this Message-ID header, if any.
pub fn find_saved_message(
    connection: &Connection,
    account_id: &str,
    message_id_header: &str,
) -> Result<Option<String>> {
    if message_id_header.is_empty() {
        return Ok(None);
    }
    let message_id = connection
        .query_row(
            "SELECT id FROM messages WHERE account_id = ?1 AND message_id_header = ?2",
            params![account_id, message_id_header],
            |row| row.get(0),
        )
        .optional()?;
    Ok(message_id)
}

fn replied_to_message_ids(parsed: &Message) -> Vec<String> {
    let mut ids: Vec<String> = Vec::new();
    for list in [parsed.references(), parsed.in_reply_to()].into_iter().flatten() {
        for id in list.iter() {
            if !ids.iter().any(|known| known == id) {
                ids.push(id.to_string());
            }
        }
    }
    ids
}

/// A message belongs to the conversation of any message it replies to, any
/// message that replied to it, and any message replying to the same one, in
/// whatever order they arrive.
fn join_conversation(
    connection: &Connection,
    account_id: &str,
    message_id_header: &str,
    replied_to_message_ids: &[String],
) -> Result<String> {
    let related_ids: Vec<&str> = std::iter::once(message_id_header)
        .chain(replied_to_message_ids.iter().map(String::as_str))
        .filter(|id| !id.is_empty())
        .collect();

    // A reply can name messages that so far sat in different conversations
    // (they arrived before the mail linking them): they all become one.
    let mut found: Vec<String> = Vec::new();
    for id in &related_ids {
        let conversation_id = connection
            .query_row(
                "SELECT conversation_id FROM conversation_message_ids WHERE account_id = ?1 AND message_id_header = ?2",
                params![account_id, id],
                |row| row.get::<_, String>(0),
            )
            .optional()?;
        if let Some(conversation_id) = conversation_id
            && !found.contains(&conversation_id)
        {
            found.push(conversation_id);
        }
    }
    let conversation_id = match found.first() {
        Some(first) => first.clone(),
        None => Ulid::generate().to_string(),
    };
    for other in found.iter().skip(1) {
        merge_conversation(connection, other, &conversation_id)?;
    }

    for id in related_ids {
        connection.execute(
            "INSERT OR IGNORE INTO conversation_message_ids (account_id, message_id_header, conversation_id)
             VALUES (?1, ?2, ?3)",
            params![account_id, id, conversation_id],
        )?;
    }
    Ok(conversation_id)
}

/// Moves everything of conversation `from` into `into`.
fn merge_conversation(connection: &Connection, from: &str, into: &str) -> Result<()> {
    connection.execute(
        "UPDATE conversation_message_ids SET conversation_id = ?2 WHERE conversation_id = ?1",
        params![from, into],
    )?;
    connection.execute(
        "UPDATE messages SET conversation_id = ?2 WHERE conversation_id = ?1",
        params![from, into],
    )?;
    connection.execute(
        "UPDATE ai_activity SET conversation_id = ?2 WHERE conversation_id = ?1",
        params![from, into],
    )?;
    Ok(())
}

/// Joins conversations saved apart that belong together, for mail saved before
/// conversations could merge.
pub fn join_split_conversations(connection: &Connection) -> Result<()> {
    let messages: Vec<(String, String, String)> = connection
        .prepare("SELECT account_id, message_id_header, replied_to_message_ids FROM messages ORDER BY received_at")?
        .query_map([], |row| Ok((row.get(0)?, row.get(1)?, row.get(2)?)))?
        .collect::<rusqlite::Result<_>>()?;
    for (account_id, message_id_header, replied_to) in messages {
        let replied_to: Vec<String> = replied_to.split_whitespace().map(str::to_owned).collect();
        join_conversation(connection, &account_id, &message_id_header, &replied_to)?;
    }
    Ok(())
}

fn first_name_and_address(addresses: Option<AddressList>) -> (String, String) {
    let Some(first) = addresses.and_then(|addresses| addresses.first()) else {
        return ("Unknown sender".to_owned(), String::new());
    };
    let email_address = first.address().unwrap_or_default().to_lowercase();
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

/// " anna@example.com marco@example.com ", so one address can be found with a
/// simple text search for " address ".
fn all_addresses<'a>(address_lists: impl IntoIterator<Item = Option<AddressList<'a>>>) -> String {
    let addresses: Vec<String> = address_lists
        .into_iter()
        .flatten()
        .flat_map(|list| list.mailboxes())
        .filter_map(|person| person.address())
        .map(str::to_lowercase)
        .collect();
    format!(" {} ", addresses.join(" "))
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
    use crate::database::{bring_schema_up_to_date, open_database};

    fn email(message_id: &str, in_reply_to: Option<&str>) -> Vec<u8> {
        let reply_header = in_reply_to
            .map(|id| format!("In-Reply-To: <{id}>\r\n"))
            .unwrap_or_default();
        format!("From: a@example.com\r\nSubject: Plans\r\nMessage-ID: <{message_id}>\r\n{reply_header}\r\nHello\r\n")
            .into_bytes()
    }

    fn conversation_of(connection: &Connection, vault_folder: &Path, raw_message: &[u8]) -> String {
        let new_message = NewMessage {
            account_id: "account",
            mailbox: "inbox",
            server_folder: None,
            server_uid: None,
            raw_message,
            is_read: false,
        };
        let message_id = save_new_message(connection, vault_folder, new_message).unwrap();
        connection
            .query_row(
                "SELECT conversation_id FROM messages WHERE id = ?1",
                [message_id],
                |row| row.get(0),
            )
            .unwrap()
    }

    #[test]
    fn replies_join_their_conversation_in_whatever_order_they_arrive() {
        let folder = tempfile::tempdir().unwrap();
        let mut connection = open_database(&folder.path().join("test.sqlite")).unwrap();
        bring_schema_up_to_date(&mut connection).unwrap();
        connection
            .execute(
                "INSERT INTO accounts (id, email_address, display_name, provider, color, created_at)
                 VALUES ('account', 'me@example.com', 'Me', 'imap', '#000', 0)",
                [],
            )
            .unwrap();

        let reply = conversation_of(&connection, folder.path(), &email("reply@x", Some("original@x")));
        let other_reply = conversation_of(&connection, folder.path(), &email("other-reply@x", Some("original@x")));
        let original = conversation_of(&connection, folder.path(), &email("original@x", None));
        let unrelated = conversation_of(&connection, folder.path(), &email("unrelated@x", None));

        assert_eq!(reply, original);
        assert_eq!(other_reply, original);
        assert_ne!(unrelated, original);
    }

    #[test]
    fn a_reply_naming_two_conversations_joins_them_into_one() {
        let folder = tempfile::tempdir().unwrap();
        let mut connection = open_database(&folder.path().join("test.sqlite")).unwrap();
        bring_schema_up_to_date(&mut connection).unwrap();
        connection
            .execute(
                "INSERT INTO accounts (id, email_address, display_name, provider, color, created_at)
                 VALUES ('account', 'me@example.com', 'Me', 'imap', '#000', 0)",
                [],
            )
            .unwrap();

        // The first mail and a later reply to a message not downloaded yet
        // start apart; the missing middle message names both.
        let first = conversation_of(&connection, folder.path(), &email("first@x", None));
        let late_reply = conversation_of(&connection, folder.path(), &email("third@x", Some("second@x")));
        assert_ne!(first, late_reply);
        let middle = format!(
            "From: a@example.com\r\nSubject: Plans\r\nMessage-ID: <second@x>\r\nIn-Reply-To: <first@x>\r\nReferences: <first@x>\r\n\r\nHi\r\n"
        );
        let joined = conversation_of(&connection, folder.path(), middle.as_bytes());

        let distinct: i64 = connection
            .query_row("SELECT count(DISTINCT conversation_id) FROM messages", [], |row| row.get(0))
            .unwrap();
        assert_eq!(distinct, 1);
        let (conversations, messages_in_it): (i64, i64) = connection
            .query_row(
                "SELECT (SELECT count(*) FROM conversations), message_count FROM conversations WHERE id = ?1",
                [&joined],
                |row| Ok((row.get(0)?, row.get(1)?)),
            )
            .unwrap();
        assert_eq!((conversations, messages_in_it), (1, 3));
    }

    #[test]
    fn preview_skips_quoted_lines_and_collapses_spaces() {
        assert_eq!(
            preview_of("Hi Anna,\n\n  sounds   good.\n> old reply\nLorenzo"),
            "Hi Anna, sounds good. Lorenzo"
        );
    }
}
