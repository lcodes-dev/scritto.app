//! Emails being written: new ones, replies and forwards. A draft is saved as
//! it is typed, so nothing is lost if the app closes.

use std::path::Path;

use anyhow::{Context, Result, anyhow, bail};
use jiff::ZonedDateTime;
use mail_parser::{AddressList, Message, MessageParser};
use percent_encoding::percent_decode_str;
use rusqlite::{Connection, OptionalExtension, params};
use serde::{Deserialize, Serialize};
use ts_rs::TS;
use ulid::Ulid;
use url::Url;

use crate::conversation::read_raw_message;
use crate::sender_addresses::read_sender_address;
use crate::time_labels::full_time_label;

#[derive(Debug, Clone, PartialEq, Deserialize, TS)]
#[serde(tag = "type", rename_all = "camelCase", rename_all_fields = "camelCase")]
#[ts(export)]
pub enum NewDraft {
    New,
    Reply {
        message_id: String,
        to_everyone: bool,
    },
    Forward {
        message_id: String,
    },
    /// A mailto: link another app opened, such as "mailto:anna@example.com?subject=Hi".
    Mailto {
        link: String,
    },
}

#[derive(Debug, Clone, PartialEq, Serialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct DraftScreen {
    pub draft_id: String,
    pub sender_address_id: String,
    pub sender_choices: Vec<SenderChoice>,
    /// "Anna Ferri <anna@example.com>, marco@example.net"
    pub to: String,
    pub cc: String,
    pub bcc: String,
    pub subject: String,
    pub body: String,
    /// The styled version of the body, or empty for plain text.
    pub body_html: String,
    /// A reply's signature and quote, at the end of its body after a line
    /// break; empty for other emails.
    pub below: String,
    /// The conversation of the email it answers, or empty.
    pub replying_to_conversation_id: String,
    pub attachments: Vec<DraftAttachment>,
    /// Remind the person when nobody replied after this many days; 0 never.
    pub follow_up_after_days: u32,
    /// Why the last try to send it failed.
    pub send_problem: String,
}

#[derive(Debug, Clone, PartialEq, Serialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct SenderChoice {
    pub sender_address_id: String,
    /// "Lorenzo <lorenzo@example.com>"
    pub label: String,
}

#[derive(Debug, Clone, PartialEq, Serialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct DraftAttachment {
    pub attachment_id: String,
    pub file_name: String,
    /// "240 KB"
    pub size_label: String,
}

/// What the composer saves as the person types.
#[derive(Debug, Clone, PartialEq, Deserialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct DraftChanges {
    pub sender_address_id: String,
    pub to: String,
    pub cc: String,
    pub bcc: String,
    pub subject: String,
    pub body: String,
    pub follow_up_after_days: u32,
}

/// Starts a draft and returns its id. Replies and forwards are sent from the
/// address the original was sent to, and quote it below the signature.
pub fn start_draft(
    connection: &Connection,
    vault_folder: &Path,
    new_draft: &NewDraft,
    now: &ZonedDateTime,
) -> Result<String> {
    match new_draft {
        NewDraft::New => start_new_email(connection),
        NewDraft::Reply {
            message_id,
            to_everyone,
        } => start_reply(connection, vault_folder, message_id, *to_everyone, now),
        NewDraft::Forward { message_id } => start_forward(connection, vault_folder, message_id, now),
        NewDraft::Mailto { link } => start_from_mailto_link(connection, link),
    }
}

/// From the first account's own address.
fn start_new_email(connection: &Connection) -> Result<String> {
    insert_draft(
        connection,
        &DraftToInsert {
            sender_address_id: first_account_address(connection)?,
            to: String::new(),
            cc: String::new(),
            subject: String::new(),
            text: String::new(),
            quote: String::new(),
            replying_to_message_id: None,
        },
    )
}

/// Takes the recipients, subject and text from the link (RFC 6068). A Bcc in
/// the link is left out, so a link can't add a hidden recipient.
fn start_from_mailto_link(connection: &Connection, link: &str) -> Result<String> {
    let link = Url::parse(link.trim()).context("This isn't an email link.")?;
    if link.scheme() != "mailto" {
        bail!("This isn't an email link.");
    }
    let field = |name: &str| -> Vec<String> {
        link.query_pairs()
            .filter(|(key, _)| key.eq_ignore_ascii_case(name))
            .map(|(_, value)| value.into_owned())
            .collect()
    };
    let path = percent_decode_str(link.path()).decode_utf8_lossy().into_owned();
    let to: Vec<String> = std::iter::once(path)
        .chain(field("to"))
        .filter(|address| !address.trim().is_empty())
        .collect();
    insert_draft(
        connection,
        &DraftToInsert {
            sender_address_id: first_account_address(connection)?,
            to: to.join(", "),
            cc: field("cc").join(", "),
            subject: field("subject").join(" "),
            text: field("body").join("\n"),
            quote: String::new(),
            replying_to_message_id: None,
        },
    )
}

fn first_account_address(connection: &Connection) -> Result<String> {
    Ok(connection.query_row(
        "SELECT id FROM accounts WHERE archived_at IS NULL ORDER BY created_at LIMIT 1",
        [],
        |row| row.get(0),
    )?)
}

fn start_reply(
    connection: &Connection,
    vault_folder: &Path,
    message_id: &str,
    to_everyone: bool,
    now: &ZonedDateTime,
) -> Result<String> {
    let original_raw = read_raw_message(connection, vault_folder, message_id)?;
    let original = parse_original(&original_raw)?;
    let mut cc = Vec::new();
    if to_everyone {
        cc.extend(people_in(original.to()));
        cc.extend(people_in(original.cc()));
        let my_addresses = my_addresses(connection)?;
        cc.retain(|(_, address)| !my_addresses.contains(&address.to_lowercase()));
    }
    insert_draft(
        connection,
        &DraftToInsert {
            sender_address_id: sender_address_the_original_went_to(connection, message_id)?,
            to: address_list(&people_in(original.reply_to().or(original.from()))),
            cc: address_list(&cc),
            subject: crate::subject::reply_subject(original.subject().unwrap_or_default()),
            text: String::new(),
            quote: quoted_reply(&original, now),
            replying_to_message_id: Some(message_id.to_owned()),
        },
    )
}

/// The original's attachments go along.
fn start_forward(
    connection: &Connection,
    vault_folder: &Path,
    message_id: &str,
    now: &ZonedDateTime,
) -> Result<String> {
    let original_raw = read_raw_message(connection, vault_folder, message_id)?;
    let original = parse_original(&original_raw)?;
    let draft_id = insert_draft(
        connection,
        &DraftToInsert {
            sender_address_id: sender_address_the_original_went_to(connection, message_id)?,
            to: String::new(),
            cc: String::new(),
            subject: crate::subject::forward_subject(original.subject().unwrap_or_default()),
            text: String::new(),
            quote: forwarded_message(&original, now),
            replying_to_message_id: None,
        },
    )?;
    for attachment in original.attachments() {
        let content_type = attachment.content_type().map_or_else(
            || "application/octet-stream".to_owned(),
            |content_type| {
                let subtype = content_type.subtype().unwrap_or("octet-stream");
                format!("{}/{subtype}", content_type.ctype())
            },
        );
        add_attachment(
            connection,
            &draft_id,
            attachment.attachment_name().unwrap_or("attachment"),
            &content_type,
            &attachment.decoded(),
        )?;
    }
    Ok(draft_id)
}

struct DraftToInsert {
    sender_address_id: String,
    to: String,
    cc: String,
    subject: String,
    /// What the person writes, above the signature.
    text: String,
    /// The replied or forwarded message, under the signature.
    quote: String,
    replying_to_message_id: Option<String>,
}

fn insert_draft(connection: &Connection, draft: &DraftToInsert) -> Result<String> {
    let draft_id = Ulid::generate().to_string();
    let signature = read_sender_address(connection, &draft.sender_address_id)?.signature;
    let body = body_with_signature(&draft.text, &signature, &draft.quote);
    // A reply's body is what is written, a line break, then its signature and quote.
    let below = if draft.replying_to_message_id.is_some() {
        body_with_signature("", &signature, &draft.quote)[1..].to_owned()
    } else {
        String::new()
    };
    connection.execute(
        "INSERT INTO drafts (id, sender_address_id, to_addresses, cc_addresses, subject, body,
                             replying_to_message_id, below, updated_at)
         VALUES (?1, ?2, ?3, ?4, ?5, ?6, ?7, ?8, unixepoch())",
        params![
            draft_id,
            draft.sender_address_id,
            draft.to,
            draft.cc,
            draft.subject,
            body,
            draft.replying_to_message_id,
            below
        ],
    )?;
    Ok(draft_id)
}

fn parse_original(raw_message: &[u8]) -> Result<Message<'_>> {
    MessageParser::default()
        .parse(raw_message)
        .ok_or_else(|| anyhow!("the original message could not be parsed"))
}

pub fn read_draft_screen(connection: &Connection, draft_id: &str) -> Result<Option<DraftScreen>> {
    let draft = connection
        .query_row(
            "SELECT sender_address_id, to_addresses, cc_addresses, bcc_addresses, subject, body,
                    follow_up_after_days, send_problem, body_html,
                    coalesce((SELECT conversation_id FROM messages WHERE messages.id = replying_to_message_id), ''),
                    below
             FROM drafts WHERE id = ?1",
            params![draft_id],
            |row| {
                Ok(DraftScreen {
                    draft_id: draft_id.to_owned(),
                    sender_address_id: row.get(0)?,
                    sender_choices: Vec::new(),
                    to: row.get(1)?,
                    cc: row.get(2)?,
                    bcc: row.get(3)?,
                    subject: row.get(4)?,
                    body: row.get(5)?,
                    body_html: row.get(8)?,
                    replying_to_conversation_id: row.get(9)?,
                    below: row.get(10)?,
                    attachments: Vec::new(),
                    follow_up_after_days: row.get(6)?,
                    send_problem: row.get(7)?,
                })
            },
        )
        .optional()?;
    let Some(mut draft) = draft else {
        return Ok(None);
    };

    draft.sender_choices = sender_choices(connection)?;

    let mut statement = connection
        .prepare("SELECT id, file_name, length(content) FROM draft_attachments WHERE draft_id = ?1 ORDER BY id")?;
    draft.attachments = statement
        .query_map(params![draft_id], |row| {
            Ok(DraftAttachment {
                attachment_id: row.get(0)?,
                file_name: row.get(1)?,
                size_label: size_label(row.get(2)?),
            })
        })?
        .collect::<rusqlite::Result<Vec<_>>>()?;
    Ok(Some(draft))
}

/// Saves what was typed. Choosing another sender address swaps the signature.
pub fn save_draft(connection: &Connection, draft_id: &str, changes: &DraftChanges) -> Result<()> {
    let sender_address_before: String = connection.query_row(
        "SELECT sender_address_id FROM drafts WHERE id = ?1",
        params![draft_id],
        |row| row.get(0),
    )?;
    let mut body = changes.body.clone();
    if sender_address_before != changes.sender_address_id {
        let signature_before = read_sender_address(connection, &sender_address_before)?.signature;
        let signature_after = read_sender_address(connection, &changes.sender_address_id)?.signature;
        if !signature_before.is_empty() {
            body = body.replacen(&signature_before, &signature_after, 1);
            connection.execute(
                "UPDATE drafts SET below = replace(below, ?2, ?3) WHERE id = ?1",
                params![draft_id, signature_before, signature_after],
            )?;
        }
    }
    connection.execute(
        "UPDATE drafts SET sender_address_id = ?2, to_addresses = ?3, cc_addresses = ?4, bcc_addresses = ?5,
                           subject = ?6, body = ?7, follow_up_after_days = ?8, updated_at = unixepoch()
         WHERE id = ?1",
        params![
            draft_id,
            changes.sender_address_id,
            changes.to,
            changes.cc,
            changes.bcc,
            changes.subject,
            body,
            changes.follow_up_after_days
        ],
    )?;
    Ok(())
}

pub fn add_attachment(
    connection: &Connection,
    draft_id: &str,
    file_name: &str,
    content_type: &str,
    content: &[u8],
) -> Result<()> {
    connection.execute(
        "INSERT INTO draft_attachments (id, draft_id, file_name, content_type, content) VALUES (?1, ?2, ?3, ?4, ?5)",
        params![Ulid::generate().to_string(), draft_id, file_name, content_type, content],
    )?;
    Ok(())
}

pub fn remove_attachment(connection: &Connection, attachment_id: &str) -> Result<()> {
    connection.execute("DELETE FROM draft_attachments WHERE id = ?1", params![attachment_id])?;
    Ok(())
}

pub fn discard_draft(connection: &Connection, draft_id: &str) -> Result<()> {
    connection.execute("DELETE FROM drafts WHERE id = ?1", params![draft_id])?;
    Ok(())
}

/// The new text goes above the signature, the quoted message below it.
fn body_with_signature(text: &str, signature: &str, quote: &str) -> String {
    let mut body = format!("{text}\n\n");
    if !signature.is_empty() {
        body.push_str(&format!("{signature}\n\n"));
    }
    body.push_str(quote);
    body
}

fn quoted_reply(original: &Message, now: &ZonedDateTime) -> String {
    let sender = people_in(original.from())
        .first()
        .map(|(name, address)| name.clone().unwrap_or_else(|| address.clone()))
        .unwrap_or_default();
    let quoted: String = original
        .body_text(0)
        .unwrap_or_default()
        .lines()
        .map(|line| format!("> {line}\n"))
        .collect();
    format!("On {}, {sender} wrote:\n{quoted}", sent_label(original, now))
}

fn forwarded_message(original: &Message, now: &ZonedDateTime) -> String {
    format!(
        "---------- Forwarded message ----------\nFrom: {}\nDate: {}\nSubject: {}\nTo: {}\n\n{}",
        address_list(&people_in(original.from())),
        sent_label(original, now),
        original.subject().unwrap_or_default(),
        address_list(&people_in(original.to())),
        original.body_text(0).unwrap_or_default()
    )
}

fn sent_label(original: &Message, now: &ZonedDateTime) -> String {
    let sent_at = original.date().map_or(0, |date| date.to_timestamp());
    full_time_label(sent_at, now)
}

fn people_in(addresses: Option<AddressList>) -> Vec<(Option<String>, String)> {
    addresses
        .into_iter()
        .flat_map(|addresses| addresses.mailboxes())
        .filter_map(|person| Some((person.name().map(str::to_owned), person.address()?.to_owned())))
        .collect()
}

/// "Anna Ferri <anna@example.com>, marco@example.net"
fn address_list(people: &[(Option<String>, String)]) -> String {
    people
        .iter()
        .map(|(name, address)| match name {
            Some(name) if name.contains([',', ';', '"']) => format!("\"{}\" <{address}>", name.replace('"', "")),
            Some(name) => format!("{name} <{address}>"),
            None => address.clone(),
        })
        .collect::<Vec<_>>()
        .join(", ")
}

fn my_addresses(connection: &Connection) -> Result<Vec<String>> {
    let mut statement = connection.prepare("SELECT lower(email_address) FROM sender_addresses")?;
    let addresses = statement
        .query_map([], |row| row.get(0))?
        .collect::<rusqlite::Result<Vec<String>>>()?;
    Ok(addresses)
}

/// Every address the person can send from, each account's own first.
fn sender_choices(connection: &Connection) -> Result<Vec<SenderChoice>> {
    let mut statement = connection.prepare(
        "SELECT id, display_name, email_address FROM sender_addresses
         ORDER BY (SELECT created_at FROM accounts WHERE accounts.id = account_id), id != account_id, email_address",
    )?;
    let choices = statement
        .query_map([], |row| {
            let display_name: String = row.get(1)?;
            let email_address: String = row.get(2)?;
            Ok(SenderChoice {
                sender_address_id: row.get(0)?,
                label: if display_name.is_empty() {
                    email_address
                } else {
                    format!("{display_name} <{email_address}>")
                },
            })
        })?
        .collect::<rusqlite::Result<Vec<_>>>()?;
    Ok(choices)
}

/// Who a quick reply to the message goes out from, before there is a draft:
/// the address the message was sent to, and the others to pick from.
#[derive(Debug, Clone, PartialEq, Serialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct ReplySenders {
    pub sender_address_id: String,
    pub sender_choices: Vec<SenderChoice>,
    /// The signature and quote a reply would have below its text.
    pub below: String,
}

pub fn read_reply_senders(
    connection: &Connection,
    vault_folder: &Path,
    message_id: &str,
    now: &ZonedDateTime,
) -> Result<ReplySenders> {
    let sender_address_id = sender_address_the_original_went_to(connection, message_id)?;
    let signature = read_sender_address(connection, &sender_address_id)?.signature;
    // Shown before the reply is started, so an email that can't be read quotes nothing.
    let original_raw = read_raw_message(connection, vault_folder, message_id).unwrap_or_default();
    let quote = parse_original(&original_raw)
        .map(|original| quoted_reply(&original, now))
        .unwrap_or_default();
    Ok(ReplySenders {
        below: body_with_signature("", &signature, &quote)[1..].to_owned(),
        sender_address_id,
        sender_choices: sender_choices(connection)?,
    })
}

/// The styled version of the draft, sent along with its plain text.
pub fn save_draft_html(connection: &Connection, draft_id: &str, html: &str) -> Result<()> {
    connection.execute(
        "UPDATE drafts SET body_html = ?2, updated_at = unixepoch() WHERE id = ?1",
        params![draft_id, html],
    )?;
    Ok(())
}

fn sender_address_the_original_went_to(connection: &Connection, message_id: &str) -> Result<String> {
    Ok(connection.query_row(
        "SELECT coalesce(
             (SELECT sender_addresses.id FROM sender_addresses
              WHERE sender_addresses.account_id = messages.account_id
                AND instr(messages.recipient_addresses, ' ' || lower(sender_addresses.email_address) || ' ')
              ORDER BY sender_addresses.id != sender_addresses.account_id DESC LIMIT 1),
             messages.account_id)
         FROM messages WHERE id = ?1",
        params![message_id],
        |row| row.get(0),
    )?)
}

fn size_label(bytes: i64) -> String {
    if bytes < 1_000 {
        format!("{bytes} bytes")
    } else if bytes < 1_000_000 {
        format!("{} KB", bytes / 1_000)
    } else {
        format!("{:.1} MB", bytes as f64 / 1_000_000.0)
    }
}
