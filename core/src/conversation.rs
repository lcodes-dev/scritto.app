use std::fs;
use std::path::Path;

use anyhow::{Context, Result, bail};
use base64::Engine;
use base64::engine::general_purpose::STANDARD as BASE64;
use jiff::ZonedDateTime;
use mail_parser::{Message, MessageParser};
use rusqlite::{Connection, OptionalExtension, params};
use serde::Serialize;
use ts_rs::TS;

use crate::brand_logos::{BrandLogo, read_brand_logo};
use crate::bundles::BUNDLE_OF_NEWEST;
use crate::html_mail::{make_html_safe_to_show, plain_text_as_html};
use crate::linked::{LinkedItem, read_issues_to_link, read_linked_to_conversation};
use crate::phishing_hints::{SenderToCheck, phishing_hints};
use crate::time_labels::{full_time_label, short_time_label};
use crate::unsubscribe::unsubscribe_way;

#[derive(Debug, Clone, PartialEq, Serialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct ConversationScreen {
    pub conversation_id: String,
    pub subject: String,
    pub account_name: String,
    pub account_color: String,
    pub is_unread: bool,
    pub is_in_inbox: bool,
    /// Oldest first, the shown message included.
    pub messages: Vec<ConversationMessage>,
    pub shown_message: ShownMessage,
    /// Issues linked to this conversation, and to-dos, events and notes made from it.
    pub linked: Vec<LinkedItem>,
    /// Open imported issues the person can link to it.
    pub issues_to_link: Vec<LinkedItem>,
    /// A reply Claude Code or Codex drafted, shown in the reply box until used.
    pub suggested_reply: Option<SuggestedReply>,
    /// Replies whose Send was pressed and that aren't in Sent yet, oldest first:
    /// still sending, or not sent because of a problem.
    pub outgoing: Vec<OutgoingReply>,
}

#[derive(Debug, Clone, PartialEq, Serialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct OutgoingReply {
    pub draft_id: String,
    pub recipients: String,
    pub preview: String,
    pub time_label: String,
    /// What went wrong; empty while it is still sending.
    pub problem: String,
}

#[derive(Debug, Clone, PartialEq, Serialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct SuggestedReply {
    pub draft_id: String,
    pub text: String,
    /// "Claude Code"
    pub suggested_by: String,
}

#[derive(Debug, Clone, PartialEq, Serialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct ConversationMessage {
    pub message_id: String,
    pub sender_name: String,
    pub sender_address: String,
    pub recipients: String,
    /// The sender's and the recipients' addresses, lowercase, for the person filter.
    pub addresses: Vec<String>,
    pub preview: String,
    pub time_label: String,
    pub date_label: String,
    pub is_unread: bool,
    pub is_shown: bool,
    pub attachment_names: Vec<String>,
}

#[derive(Debug, Clone, PartialEq, Serialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct ShownMessage {
    pub message_id: String,
    pub sender_name: String,
    pub sender_address: String,
    pub recipients: String,
    pub date_label: String,
    /// Safe to show. Images from other websites are left out until loaded.
    pub body_html: String,
    pub attachment_names: Vec<String>,
    pub has_remote_images: bool,
    pub always_load_images_from_sender: bool,
    /// Signs that the email pretends to come from someone else.
    pub phishing_hints: Vec<String>,
    /// The sender's domain vouched for the email (DMARC passed).
    pub sender_is_verified: bool,
    /// The logo the sender's domain publishes, as a data address.
    pub brand_logo: Option<String>,
    /// "newsletters" or "notifications" when the sender's mail is bundled.
    pub bundle: Option<String>,
    /// The email says how to leave its list, and the person hasn't yet.
    pub can_unsubscribe: bool,
    pub is_unsubscribed: bool,
    /// From, Reply-To, To, Cc and Bcc with everyone's name and address, for
    /// when the person wants to see who exactly it was between.
    pub address_lines: Vec<AddressLine>,
    /// A meeting the email invites to, shown as a small card inside it.
    pub meeting: Option<MeetingInEmail>,
}

#[derive(Debug, Clone, PartialEq, Serialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct MeetingInEmail {
    pub invitation_id: String,
    pub title: String,
    /// "Sat 5 Dec · 08:30–13:00"
    pub when_label: String,
    pub location: String,
    pub is_in_calendar: bool,
}

#[derive(Debug, Clone, PartialEq, Serialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct AddressLine {
    /// "From", "Reply to", "To", "Cc" or "Bcc"
    pub label: String,
    /// "Anna Ferri <anna@example.com>", one for each person
    pub people: Vec<String>,
}

struct StoredMessage {
    message_id: String,
    sender_name: String,
    sender_address: String,
    recipients: String,
    subject: String,
    recipient_addresses: String,
    preview: String,
    received_at: i64,
    is_unread: bool,
    mailbox: String,
    has_attachments: bool,
    has_remote_images: bool,
    raw_message_file: String,
}

const SELECT_STORED_MESSAGES: &str =
    "SELECT messages.id, sender_name, sender_address, recipients, subject, preview, received_at, is_read,
            mailbox, has_remote_images, raw_message_file, accounts.email_address, recipient_addresses,
            has_attachments
     FROM messages JOIN accounts ON accounts.id = messages.account_id";

fn stored_message(row: &rusqlite::Row) -> rusqlite::Result<StoredMessage> {
    let sender_address: String = row.get(2)?;
    let user_address: String = row.get(11)?;
    Ok(StoredMessage {
        message_id: row.get(0)?,
        sender_name: if sender_address == user_address {
            "Me".to_owned()
        } else {
            row.get(1)?
        },
        sender_address,
        recipients: row.get(3)?,
        subject: crate::subject::shown_subject(&row.get::<_, String>(4)?),
        preview: row.get(5)?,
        received_at: row.get(6)?,
        is_unread: !row.get::<_, bool>(7)?,
        mailbox: row.get(8)?,
        has_remote_images: row.get(9)?,
        raw_message_file: row.get(10)?,
        recipient_addresses: row.get(12)?,
        has_attachments: row.get(13)?,
    })
}

/// Shows `shown_message_id`, or the newest message when it's not given.
/// Trashed messages are left out, unless the whole conversation is in the trash.
pub fn read_conversation_screen(
    connection: &Connection,
    vault_folder: &Path,
    conversation_id: &str,
    shown_message_id: Option<&str>,
    now: &ZonedDateTime,
) -> Result<Option<ConversationScreen>> {
    let mut statement = connection.prepare(
        &format!("{SELECT_STORED_MESSAGES} WHERE conversation_id = ?1 ORDER BY received_at"),
    )?;
    let mut stored_messages = statement
        .query_map(params![conversation_id], stored_message)?
        .collect::<rusqlite::Result<Vec<_>>>()?;
    if stored_messages.iter().any(|message| message.mailbox != "trash") {
        stored_messages.retain(|message| message.mailbox != "trash");
    }
    let (Some(first), Some(newest)) = (stored_messages.first(), stored_messages.last()) else {
        return Ok(None);
    };

    let (account_name, account_color): (String, String) = connection.query_row(
        "SELECT display_name, color FROM accounts JOIN messages ON messages.account_id = accounts.id
         WHERE messages.id = ?1",
        params![first.message_id],
        |row| Ok((row.get(0)?, row.get(1)?)),
    )?;
    let shown = shown_message_id
        .and_then(|id| stored_messages.iter().find(|message| message.message_id == id))
        .unwrap_or(newest);

    let messages = stored_messages
        .iter()
        .map(|message| ConversationMessage {
            message_id: message.message_id.clone(),
            sender_name: message.sender_name.clone(),
            sender_address: message.sender_address.clone(),
            recipients: message.recipients.clone(),
            addresses: std::iter::once(message.sender_address.to_lowercase())
                .chain(message.recipient_addresses.split_whitespace().map(str::to_owned))
                .collect(),
            preview: message.preview.clone(),
            time_label: short_time_label(message.received_at, now),
            date_label: full_time_label(message.received_at, now),
            is_unread: message.is_unread,
            is_shown: message.message_id == shown.message_id,
            attachment_names: if message.has_attachments {
                attachment_names_of(vault_folder, &message.raw_message_file)
            } else {
                Vec::new()
            },
        })
        .collect();

    Ok(Some(ConversationScreen {
        conversation_id: conversation_id.to_owned(),
        subject: first.subject.clone(),
        account_name,
        account_color,
        is_unread: stored_messages.iter().any(|message| message.is_unread),
        is_in_inbox: stored_messages.iter().any(|message| message.mailbox == "inbox"),
        messages,
        shown_message: read_shown_message(connection, vault_folder, shown, now)?,
        linked: read_linked_to_conversation(connection, conversation_id, now)?,
        issues_to_link: read_issues_to_link(connection, conversation_id)?,
        suggested_reply: read_suggested_reply(connection, conversation_id)?,
        outgoing: read_outgoing_replies(connection, conversation_id, now)?,
    }))
}

fn read_suggested_reply(connection: &Connection, conversation_id: &str) -> Result<Option<SuggestedReply>> {
    Ok(connection
        .query_row(
            "SELECT id, suggested_text, suggested_by FROM drafts
             WHERE suggested_by != '' AND send_at IS NULL
               AND replying_to_message_id IN (SELECT id FROM messages WHERE conversation_id = ?1)
             ORDER BY updated_at DESC LIMIT 1",
            params![conversation_id],
            |row| {
                Ok(SuggestedReply {
                    draft_id: row.get(0)?,
                    text: row.get(1)?,
                    suggested_by: row.get(2)?,
                })
            },
        )
        .optional()?)
}

fn read_outgoing_replies(
    connection: &Connection,
    conversation_id: &str,
    now: &ZonedDateTime,
) -> Result<Vec<OutgoingReply>> {
    let mut statement = connection.prepare(
        "SELECT id, to_addresses, body, below, updated_at, send_problem FROM drafts
         WHERE (send_at IS NOT NULL OR send_problem != '')
           AND replying_to_message_id IN (SELECT id FROM messages WHERE conversation_id = ?1)
         ORDER BY updated_at",
    )?;
    let replies = statement
        .query_map(params![conversation_id], |row| {
            let body: String = row.get(2)?;
            let below: String = row.get(3)?;
            let written = body.strip_suffix(below.as_str()).unwrap_or(&body);
            let preview: String = written.split_whitespace().collect::<Vec<_>>().join(" ").chars().take(160).collect();
            Ok(OutgoingReply {
                draft_id: row.get(0)?,
                recipients: row.get(1)?,
                preview,
                time_label: short_time_label(row.get(4)?, now),
                problem: row.get(5)?,
            })
        })?
        .collect::<rusqlite::Result<Vec<_>>>()?;
    Ok(replies)
}

/// The names of the files attached to a saved message (not the images shown in it).
fn attachment_names_of(vault_folder: &Path, raw_message_file: &str) -> Vec<String> {
    let Ok(raw_message) = read_saved_message(vault_folder, raw_message_file) else {
        return Vec::new();
    };
    MessageParser::default()
        .parse(&raw_message)
        .map(|parsed| attachment_names(&parsed))
        .unwrap_or_default()
}

fn attachment_names(parsed: &Message) -> Vec<String> {
    parsed
        .attachments()
        .filter(|attachment| attachment.content_id().is_none())
        .map(|attachment| attachment.attachment_name().unwrap_or("attachment").to_owned())
        .collect()
}

/// Saves the message's `index`th attachment (as `attachment_names` lists them)
/// in `folder`, under a name no other file there has, and returns its path.
pub fn save_attachment(
    connection: &Connection,
    vault_folder: &Path,
    message_id: &str,
    index: usize,
    folder: &Path,
) -> Result<std::path::PathBuf> {
    let raw_message = read_raw_message(connection, vault_folder, message_id)?;
    let Some(parsed) = MessageParser::default().parse(&raw_message) else {
        bail!("the saved message could not be parsed");
    };
    let Some(attachment) = parsed
        .attachments()
        .filter(|attachment| attachment.content_id().is_none())
        .nth(index)
    else {
        bail!("This email has no such attachment.");
    };
    let name = safe_file_name(attachment.attachment_name().unwrap_or("attachment"));
    let contents = attachment.decoded();
    // Saved before and still there: that copy is used, not a new one.
    if let Some(saved) = same_file_in(folder, &name, &contents) {
        return Ok(saved);
    }
    let path = free_path(folder, &name);
    fs::write(&path, &contents).with_context(|| format!("saving {}", path.display()))?;
    Ok(path)
}

/// `folder/name`, or a numbered copy of it, holding exactly `contents`.
fn same_file_in(folder: &Path, name: &str, contents: &[u8]) -> Option<std::path::PathBuf> {
    numbered_paths(folder, name)
        .take(50)
        .take_while(|path| path.exists())
        .find(|path| {
            fs::metadata(path).is_ok_and(|metadata| metadata.len() == contents.len() as u64)
                && fs::read(path).is_ok_and(|saved| saved == contents)
        })
}

/// Saves every attachment of the message in one zip file in `folder`, named
/// after the email's subject, and returns its path.
pub fn save_attachments_as_zip(
    connection: &Connection,
    vault_folder: &Path,
    message_id: &str,
    folder: &Path,
) -> Result<std::path::PathBuf> {
    use std::io::Write;

    let raw_message = read_raw_message(connection, vault_folder, message_id)?;
    let Some(parsed) = MessageParser::default().parse(&raw_message) else {
        bail!("the saved message could not be parsed");
    };
    let attachments: Vec<_> = parsed
        .attachments()
        .filter(|attachment| attachment.content_id().is_none())
        .collect();
    if attachments.is_empty() {
        bail!("This email has no attachments.");
    }
    let subject = safe_file_name(crate::subject::base_subject(parsed.subject().unwrap_or("Attachments")));
    let path = free_path(folder, &format!("{subject}.zip"));
    let mut zip = zip::ZipWriter::new(fs::File::create(&path).with_context(|| format!("saving {}", path.display()))?);
    let options = zip::write::SimpleFileOptions::default().compression_method(zip::CompressionMethod::Deflated);
    let mut names_used: Vec<String> = Vec::new();
    for attachment in attachments {
        let mut name = safe_file_name(attachment.attachment_name().unwrap_or("attachment"));
        let original = name.clone();
        let mut number = 2;
        while names_used.contains(&name) {
            name = match original.rsplit_once('.') {
                Some((stem, extension)) if !stem.is_empty() => format!("{stem} ({number}).{extension}"),
                _ => format!("{original} ({number})"),
            };
            number += 1;
        }
        zip.start_file(name.as_str(), options)?;
        zip.write_all(&attachment.decoded())?;
        names_used.push(name);
    }
    zip.finish()?;
    Ok(path)
}

/// "preventivi" for "R: Re: preventivi".
/// The name without folders or characters file systems refuse.
fn safe_file_name(name: &str) -> String {
    let cleaned: String = name
        .chars()
        .map(|character| match character {
            '/' | '\\' | ':' => '-',
            character if character.is_control() => ' ',
            character => character,
        })
        .collect();
    let cleaned = cleaned.trim().trim_start_matches('.').trim().to_owned();
    if cleaned.is_empty() { "attachment".to_owned() } else { cleaned }
}

/// `folder/name`, then `folder/name (2).ext`, `folder/name (3).ext` and so on.
fn numbered_paths(folder: &Path, name: &str) -> impl Iterator<Item = std::path::PathBuf> {
    let folder = folder.to_owned();
    let (stem, extension) = match name.rsplit_once('.') {
        Some((stem, extension)) if !stem.is_empty() => (stem.to_owned(), format!(".{extension}")),
        _ => (name.to_owned(), String::new()),
    };
    let first = folder.join(name);
    std::iter::once(first).chain((2..).map(move |number| folder.join(format!("{stem} ({number}){extension}"))))
}

/// `folder/name`, or `folder/name (2).ext` and so on when that is taken.
fn free_path(folder: &Path, name: &str) -> std::path::PathBuf {
    numbered_paths(folder, name).find(|path| !path.exists()).unwrap()
}

/// One message of a conversation as it shows open, whichever it is.
pub fn read_message(
    connection: &Connection,
    vault_folder: &Path,
    message_id: &str,
    now: &ZonedDateTime,
) -> Result<Option<ShownMessage>> {
    let stored = connection
        .query_row(
            &format!("{SELECT_STORED_MESSAGES} WHERE messages.id = ?1"),
            params![message_id],
            stored_message,
        )
        .optional()?;
    stored
        .map(|stored| read_shown_message(connection, vault_folder, &stored, now))
        .transpose()
}

fn read_shown_message(
    connection: &Connection,
    vault_folder: &Path,
    shown: &StoredMessage,
    now: &ZonedDateTime,
) -> Result<ShownMessage> {
    let raw_message = read_saved_message(vault_folder, &shown.raw_message_file)?;
    let Some(parsed) = MessageParser::default().parse(&raw_message) else {
        bail!("the saved message could not be parsed");
    };
    let always_load_images_from_sender = connection.query_row(
        "SELECT count(*) > 0 FROM senders_with_images_allowed WHERE sender_address = ?1",
        params![shown.sender_address],
        |row| row.get(0),
    )?;
    let sender_is_known = connection.query_row(
        "SELECT EXISTS (SELECT 1 FROM people_i_wrote_to WHERE email_address = ?1)
             OR EXISTS (SELECT 1 FROM sender_decisions WHERE sender_or_domain = ?1 AND decision = 'allowed')",
        params![shown.sender_address],
        |row| row.get(0),
    )?;
    let display_name = parsed
        .from()
        .and_then(|from| from.first().and_then(|person| person.name().map(str::to_owned)))
        .unwrap_or_default();
    let reply_to_address = parsed.reply_to().and_then(|reply_to| {
        reply_to
            .first()
            .and_then(|person| person.address().map(str::to_lowercase))
    });
    let authentication_results = parsed
        .headers()
        .get("Authentication-Results")
        .map(|header| String::from_utf8_lossy(header.raw_value()).into_owned());
    let sender_is_verified = authentication_results
        .as_deref()
        .is_some_and(|results| results.to_lowercase().contains("dmarc=pass"));
    let brand_logo = match read_brand_logo(connection, sender_domain(&shown.sender_address))? {
        BrandLogo::Known(logo) if sender_is_verified => logo,
        _ => None,
    };
    let bundle = connection.query_row(
        &format!("SELECT {BUNDLE_OF_NEWEST} FROM messages AS newest WHERE id = ?1"),
        params![shown.message_id],
        |row| row.get(0),
    )?;
    let is_unsubscribed: bool = connection.query_row(
        "SELECT EXISTS (SELECT 1 FROM unsubscribed_senders WHERE sender_address = ?1)",
        params![shown.sender_address.to_lowercase()],
        |row| row.get(0),
    )?;
    let phishing_hints = phishing_hints(&SenderToCheck {
        display_name: &display_name,
        address: &shown.sender_address,
        reply_to_address: reply_to_address.as_deref(),
        authentication_results: authentication_results.as_deref(),
        is_known: sender_is_known,
    });
    Ok(ShownMessage {
        message_id: shown.message_id.clone(),
        sender_name: shown.sender_name.clone(),
        sender_address: shown.sender_address.clone(),
        recipients: shown.recipients.clone(),
        date_label: full_time_label(shown.received_at, now),
        body_html: safe_body_html(&parsed),
        attachment_names: attachment_names(&parsed),
        has_remote_images: shown.has_remote_images,
        always_load_images_from_sender,
        phishing_hints,
        sender_is_verified,
        brand_logo,
        bundle,
        can_unsubscribe: !is_unsubscribed && unsubscribe_way(&parsed).is_some(),
        is_unsubscribed,
        address_lines: address_lines(&parsed),
        meeting: read_meeting_in_email(connection, &shown.message_id, now)?,
    })
}

fn read_meeting_in_email(connection: &Connection, message_id: &str, now: &ZonedDateTime) -> Result<Option<MeetingInEmail>> {
    if !crate::settings::is_on(connection, "find_meetings_in_mail")? {
        return Ok(None);
    }
    let meeting = connection
        .query_row(
            &format!(
                "SELECT id, title, starts_at, ends_at, is_all_day, location, NOT ({}) FROM invitations
                 WHERE message_id = ?1 ORDER BY starts_at LIMIT 1",
                crate::invitations::NOT_IN_A_CALENDAR_YET
            ),
            params![message_id],
            |row| {
                Ok((
                    row.get::<_, String>(0)?,
                    row.get::<_, String>(1)?,
                    row.get::<_, i64>(2)?,
                    row.get::<_, i64>(3)?,
                    row.get::<_, bool>(4)?,
                    row.get::<_, String>(5)?,
                    row.get::<_, bool>(6)?,
                ))
            },
        )
        .optional()?;
    Ok(meeting.map(|(invitation_id, title, starts_at, ends_at, is_all_day, location, is_in_calendar)| {
        let starts = crate::time_labels::local_time(starts_at, now);
        let when_label = if is_all_day {
            starts.strftime("%a %-d %b · all day").to_string()
        } else {
            format!(
                "{}–{}",
                starts.strftime("%a %-d %b · %H:%M"),
                crate::time_labels::local_time(ends_at, now).strftime("%H:%M")
            )
        };
        MeetingInEmail { invitation_id, title, when_label, location, is_in_calendar }
    }))
}

fn address_lines(parsed: &Message) -> Vec<AddressLine> {
    let lists = [
        ("From", parsed.from()),
        ("Reply to", parsed.reply_to().filter(|reply_to| Some(*reply_to) != parsed.from())),
        ("To", parsed.to()),
        ("Cc", parsed.cc()),
        ("Bcc", parsed.bcc()),
    ];
    lists
        .into_iter()
        .filter_map(|(label, list)| {
            let people: Vec<String> = list?
                .mailboxes()
                .filter_map(|person| {
                    let address = person.address()?;
                    Some(match person.name().map(str::trim).filter(|name| !name.is_empty()) {
                        Some(name) => format!("{name} <{address}>"),
                        None => address.to_owned(),
                    })
                })
                .collect();
            (!people.is_empty()).then(|| AddressLine {
                label: label.to_owned(),
                people,
            })
        })
        .collect()
}

pub fn sender_domain(sender_address: &str) -> &str {
    sender_address.rsplit('@').next().unwrap_or_default()
}

/// The safe HTML of a saved message, for loading its remote images.
pub fn read_safe_body_html(connection: &Connection, vault_folder: &Path, message_id: &str) -> Result<String> {
    let raw_message = read_raw_message(connection, vault_folder, message_id)?;
    let Some(parsed) = MessageParser::default().parse(&raw_message) else {
        bail!("the saved message could not be parsed");
    };
    Ok(safe_body_html(&parsed))
}

/// The message exactly as it came from the server.
pub fn read_raw_message(connection: &Connection, vault_folder: &Path, message_id: &str) -> Result<Vec<u8>> {
    let raw_message_file: String = connection.query_row(
        "SELECT raw_message_file FROM messages WHERE id = ?1",
        params![message_id],
        |row| row.get(0),
    )?;
    read_saved_message(vault_folder, &raw_message_file)
}

pub fn read_saved_message(vault_folder: &Path, raw_message_file: &str) -> Result<Vec<u8>> {
    fs::read(vault_folder.join(raw_message_file))
        .with_context(|| format!("reading the saved copy of {raw_message_file}"))
}

/// Images sent inside the email (cid: addresses) are shown in place.
fn safe_body_html(parsed: &Message) -> String {
    let has_html_body = parsed.html_body().any(|part| part.is_content_type("text", "html"));
    if !has_html_body {
        return plain_text_as_html(&parsed.body_text(0).unwrap_or_default());
    }
    let mut html = make_html_safe_to_show(&parsed.body_html(0).unwrap_or_default());
    for part in parsed.parts() {
        let (Some(content_id), Some(content_type)) = (part.content_id(), part.content_type()) else {
            continue;
        };
        let mime_type = format!(
            "{}/{}",
            content_type.ctype(),
            content_type.subtype().unwrap_or_default()
        );
        let image = format!("data:{mime_type};base64,{}", BASE64.encode(part.decoded()));
        html = html.replace(&format!("\"cid:{content_id}\""), &format!("\"{image}\""));
    }
    html
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn an_attachment_is_saved_beside_others_of_the_same_name() {
        let folder = tempfile::tempdir().unwrap();
        fs::write(folder.path().join("report.pdf"), b"old").unwrap();
        assert_eq!(free_path(folder.path(), "report.pdf"), folder.path().join("report (2).pdf"));
        fs::write(folder.path().join("report (2).pdf"), b"new").unwrap();
        assert_eq!(same_file_in(folder.path(), "report.pdf", b"new"), Some(folder.path().join("report (2).pdf")));
        assert_eq!(same_file_in(folder.path(), "report.pdf", b"other"), None);
        assert_eq!(safe_file_name("../a/b:c.pdf"), "-a-b-c.pdf");
    }

    #[test]
    fn all_attachments_go_in_one_zip_named_after_the_subject() {
        let folder = tempfile::tempdir().unwrap();
        let connection = Connection::open_in_memory().unwrap();
        connection
            .execute_batch(
                "CREATE TABLE messages (id TEXT, raw_message_file TEXT);
                 INSERT INTO messages VALUES ('m', 'm.eml');",
            )
            .unwrap();
        let email = "From: a@example.com\r\nSubject: Quotes\r\nMIME-Version: 1.0\r\n\
Content-Type: multipart/mixed; boundary=b\r\n\r\n--b\r\nContent-Type: text/plain\r\n\r\nHi\r\n\
--b\r\nContent-Type: application/pdf; name=a.pdf\r\nContent-Disposition: attachment; filename=a.pdf\r\n\r\nPDF1\r\n\
--b\r\nContent-Type: application/pdf; name=a.pdf\r\nContent-Disposition: attachment; filename=a.pdf\r\n\r\nPDF2\r\n--b--\r\n";
        fs::write(folder.path().join("m.eml"), email).unwrap();

        let zip_path = save_attachments_as_zip(&connection, folder.path(), "m", folder.path()).unwrap();

        assert_eq!(zip_path, folder.path().join("Quotes.zip"));
        let archive = zip::ZipArchive::new(fs::File::open(zip_path).unwrap()).unwrap();
        let mut names: Vec<_> = archive.file_names().map(|name| name.unwrap().into_owned()).collect();
        names.sort();
        assert_eq!(names, ["a (2).pdf", "a.pdf"]);
    }
}
