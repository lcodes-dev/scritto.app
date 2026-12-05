use std::fs;
use std::path::Path;

use anyhow::{Context, Result, bail};
use base64::Engine;
use base64::engine::general_purpose::STANDARD as BASE64;
use jiff::ZonedDateTime;
use mail_parser::{Message, MessageParser};
use rusqlite::{Connection, params};
use serde::Serialize;
use ts_rs::TS;

use crate::brand_logos::{BrandLogo, read_brand_logo};
use crate::bundles::BUNDLE_OF_NEWEST;
use crate::html_mail::{make_html_safe_to_show, plain_text_as_html};
use crate::icalendar::all_day_date;
use crate::notes;
use crate::phishing_hints::{SenderToCheck, phishing_hints};
use crate::time_labels::{day_label, full_time_label, local_time, short_time_label};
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
    /// To-dos, events and reminders made from this conversation.
    pub links: Vec<PlanLink>,
}

#[derive(Debug, Clone, PartialEq, Serialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct PlanLink {
    /// "todo", "event", "reminder" or "note"
    pub kind: String,
    pub id: String,
    /// "To-do · Tomorrow", "Call with Kiko · Today 15:00", "Reminder · Sat 10:00"
    pub label: String,
    pub colour: String,
}

#[derive(Debug, Clone, PartialEq, Serialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct ConversationMessage {
    pub message_id: String,
    pub sender_name: String,
    pub preview: String,
    pub time_label: String,
    pub is_unread: bool,
    pub is_shown: bool,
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
}

struct StoredMessage {
    message_id: String,
    sender_name: String,
    sender_address: String,
    recipients: String,
    subject: String,
    preview: String,
    received_at: i64,
    is_unread: bool,
    mailbox: String,
    has_remote_images: bool,
    raw_message_file: String,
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
        "SELECT messages.id, sender_name, sender_address, recipients, subject, preview, received_at, is_read,
                mailbox, has_remote_images, raw_message_file, accounts.email_address
         FROM messages JOIN accounts ON accounts.id = messages.account_id
         WHERE conversation_id = ?1
         ORDER BY received_at",
    )?;
    let mut stored_messages = statement
        .query_map(params![conversation_id], |row| {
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
                subject: row.get(4)?,
                preview: row.get(5)?,
                received_at: row.get(6)?,
                is_unread: !row.get::<_, bool>(7)?,
                mailbox: row.get(8)?,
                has_remote_images: row.get(9)?,
                raw_message_file: row.get(10)?,
            })
        })?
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
            preview: message.preview.clone(),
            time_label: short_time_label(message.received_at, now),
            is_unread: message.is_unread,
            is_shown: message.message_id == shown.message_id,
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
        links: read_plan_links(connection, conversation_id, now)?
            .into_iter()
            .chain(
                notes::notes_about_conversation(connection, conversation_id)?
                    .into_iter()
                    .map(|(note_id, title)| PlanLink {
                        kind: "note".to_owned(),
                        id: note_id,
                        label: format!("Note · {title}"),
                        colour: "#8e4ec6".to_owned(),
                    }),
            )
            .collect(),
    }))
}

fn read_plan_links(connection: &Connection, conversation_id: &str, now: &ZonedDateTime) -> Result<Vec<PlanLink>> {
    let mut statement = connection.prepare(
        "SELECT 'todo', todos.id, todos.title, todos.due_on, coalesce(todo_lists.colour, '#9aa0aa'), 0
         FROM todos LEFT JOIN todo_lists ON todo_lists.id = todos.list_id
         WHERE todos.done_at IS NULL AND todos.deleted_at IS NULL AND todos.note_id IS NULL
           AND todos.from_message_id IN (SELECT id FROM messages WHERE conversation_id = ?1)
         UNION ALL
         SELECT 'event', events.id, events.title, events.starts_at, calendars.colour, events.is_all_day
         FROM events JOIN calendars ON calendars.id = events.calendar_id
         WHERE events.deleted_at IS NULL
           AND events.from_message_id IN (SELECT id FROM messages WHERE conversation_id = ?1)
         UNION ALL
         SELECT 'reminder', id, title, remind_at, '#e08a00', 0 FROM reminders
         WHERE done_at IS NULL AND from_message_id IN (SELECT id FROM messages WHERE conversation_id = ?1)",
    )?;
    let links = statement
        .query_map(params![conversation_id], |row| {
            let kind: String = row.get(0)?;
            let title: String = row.get(2)?;
            let when = match kind.as_str() {
                "todo" => row
                    .get::<_, Option<String>>(3)?
                    .and_then(|day| day.parse().ok())
                    .map(|day| day_label(day, now.date())),
                "event" if row.get::<_, bool>(5)? => Some(day_label(all_day_date(row.get(3)?), now.date())),
                _ => {
                    let moment = local_time(row.get(3)?, now);
                    Some(format!(
                        "{} {}",
                        day_label(moment.date(), now.date()),
                        moment.strftime("%H:%M")
                    ))
                }
            };
            let name = match kind.as_str() {
                "todo" => "To-do".to_owned(),
                "reminder" => "Reminder".to_owned(),
                _ => title,
            };
            Ok(PlanLink {
                label: match when {
                    Some(when) => format!("{name} · {when}"),
                    None => name,
                },
                kind,
                id: row.get(1)?,
                colour: row.get(4)?,
            })
        })?
        .collect::<rusqlite::Result<Vec<_>>>()?;
    Ok(links)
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
        attachment_names: parsed
            .attachments()
            .filter(|attachment| attachment.content_id().is_none())
            .map(|attachment| attachment.attachment_name().unwrap_or("attachment").to_owned())
            .collect(),
        has_remote_images: shown.has_remote_images,
        always_load_images_from_sender,
        phishing_hints,
        sender_is_verified,
        brand_logo,
        bundle,
        can_unsubscribe: !is_unsubscribed && unsubscribe_way(&parsed).is_some(),
        is_unsubscribed,
    })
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
