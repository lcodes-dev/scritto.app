//! Sending: a draft whose Send was pressed waits in the outbox until its
//! `send_at`, so Undo can still take it back. Then it is sent with SMTP and a
//! copy is kept in Sent.

use std::path::Path;
use std::str::FromStr;
use std::time::{Duration, SystemTime};

use anyhow::{Context, Result, anyhow, bail};
use jiff::{Timestamp, ToSpan, ZonedDateTime};
use lettre::message::header::ContentType;
use lettre::message::{Attachment, Mailbox, Mailboxes, MultiPart, SinglePart};
use lettre::transport::smtp::authentication::{Credentials, Mechanism};
use lettre::transport::smtp::client::{Tls, TlsParameters};
use lettre::{AsyncSmtpTransport, AsyncTransport, Message, Tokio1Executor};
use mail_parser::MessageParser;
use rusqlite::{Connection, OptionalExtension, params};
use ulid::Ulid;

use crate::accounts::MailServer;
use crate::conversation::read_raw_message;
use crate::imap_connection::SignIn;
use crate::mail_store::{NewMessage, save_new_message};
use crate::sender_addresses::read_sender_address;
use crate::todos::tick_off_todos_for_reply;

/// How long a sent email waits in the outbox, for Undo.
pub const SECONDS_TO_UNDO_SEND: i64 = 10;

const SMTP_TIMEOUT: Duration = Duration::from_secs(30);

pub struct EmailToSend {
    pub draft_id: String,
    pub account_id: String,
    pub email: Message,
    pub follow_up_after_days: i64,
}

/// The drafts whose Send was pressed and whose wait for Undo is over.
pub fn drafts_due_to_send(connection: &Connection, now: Timestamp) -> Result<Vec<String>> {
    let mut statement = connection.prepare("SELECT id FROM drafts WHERE send_at <= ?1 ORDER BY send_at")?;
    let draft_ids = statement
        .query_map(params![now.as_second()], |row| row.get(0))?
        .collect::<rusqlite::Result<Vec<String>>>()?;
    Ok(draft_ids)
}

/// Every draft whose Send was pressed, also those still waiting for Undo.
pub fn drafts_in_outbox(connection: &Connection) -> Result<Vec<String>> {
    let mut statement = connection.prepare("SELECT id FROM drafts WHERE send_at IS NOT NULL ORDER BY send_at")?;
    let draft_ids = statement
        .query_map([], |row| row.get(0))?
        .collect::<rusqlite::Result<Vec<String>>>()?;
    Ok(draft_ids)
}

/// When the next email in the outbox is due, in Unix seconds.
pub fn next_send_at(connection: &Connection) -> Result<Option<i64>> {
    Ok(connection.query_row("SELECT min(send_at) FROM drafts", [], |row| row.get(0))?)
}

struct DraftToSend {
    sender_address_id: String,
    to: String,
    cc: String,
    bcc: String,
    subject: String,
    body: String,
    body_html: String,
    replying_to_message_id: Option<String>,
    follow_up_after_days: i64,
}

pub fn build_email(
    connection: &Connection,
    vault_folder: &Path,
    draft_id: &str,
    now: &ZonedDateTime,
) -> Result<EmailToSend> {
    let draft = connection.query_row(
        "SELECT sender_address_id, to_addresses, cc_addresses, bcc_addresses, subject, body,
                replying_to_message_id, follow_up_after_days, body_html
         FROM drafts WHERE id = ?1",
        params![draft_id],
        |row| {
            Ok(DraftToSend {
                sender_address_id: row.get(0)?,
                to: row.get(1)?,
                cc: row.get(2)?,
                bcc: row.get(3)?,
                subject: row.get(4)?,
                body: row.get(5)?,
                replying_to_message_id: row.get(6)?,
                follow_up_after_days: row.get(7)?,
                body_html: row.get(8)?,
            })
        },
    )?;
    let sender = read_sender_address(connection, &draft.sender_address_id)?;
    let account_id: String = connection.query_row(
        "SELECT account_id FROM sender_addresses WHERE id = ?1",
        params![draft.sender_address_id],
        |row| row.get(0),
    )?;

    let from_address = sender
        .email_address
        .parse()
        .with_context(|| format!("{} isn't a valid address.", sender.email_address))?;
    let from_name = (!sender.display_name.is_empty()).then(|| sender.display_name.clone());
    let domain = sender.email_address.rsplit('@').next().unwrap_or("localhost");
    let mut email = Message::builder()
        .from(Mailbox::new(from_name, from_address))
        .subject(draft.subject)
        .date(SystemTime::UNIX_EPOCH + Duration::from_secs(now.timestamp().as_second() as u64))
        .message_id(Some(format!(
            "<{}@{domain}>",
            Ulid::generate().to_string().to_lowercase()
        )));
    let to = people(&draft.to)?;
    let cc = people(&draft.cc)?;
    let bcc = people(&draft.bcc)?;
    if to.is_empty() && cc.is_empty() && bcc.is_empty() {
        bail!("Add someone to send it to.");
    }
    for person in to {
        email = email.to(person);
    }
    for person in cc {
        email = email.cc(person);
    }
    for person in bcc {
        email = email.bcc(person);
    }
    if let Some(replying_to) = draft.replying_to_message_id {
        let original = read_raw_message(connection, vault_folder, &replying_to)?;
        if let Some(original) = MessageParser::default().parse(&original)
            && let Some(original_id) = original.message_id()
        {
            let mut references: Vec<String> = original
                .references()
                .map(|ids| ids.iter().map(|id| format!("<{id}>")).collect())
                .unwrap_or_default();
            references.push(format!("<{original_id}>"));
            email = email
                .in_reply_to(format!("<{original_id}>"))
                .references(references.join(" "));
        }
    }

    let mut statement = connection
        .prepare("SELECT file_name, content_type, content FROM draft_attachments WHERE draft_id = ?1 ORDER BY id")?;
    let attachments = statement
        .query_map(params![draft_id], |row| Ok((row.get(0)?, row.get(1)?, row.get(2)?)))?
        .collect::<rusqlite::Result<Vec<(String, String, Vec<u8>)>>>()?;
    // A styled reply goes out as both, so every app shows one of them.
    let styled = (!draft.body_html.is_empty()).then(|| styled_body(&draft.body, &draft.body_html, domain));
    let email = if attachments.is_empty() {
        match styled {
            Some(styled) => email.multipart(styled)?,
            None => email.singlepart(SinglePart::plain(draft.body))?,
        }
    } else {
        let mut parts = match styled {
            Some(styled) => MultiPart::mixed().multipart(styled),
            None => MultiPart::mixed().singlepart(SinglePart::plain(draft.body)),
        };
        for (file_name, content_type, content) in attachments {
            let content_type = ContentType::parse(&content_type)
                .unwrap_or_else(|_| ContentType::parse("application/octet-stream").unwrap());
            parts = parts.singlepart(Attachment::new(file_name).body(content, content_type));
        }
        email.multipart(parts)?
    };
    Ok(EmailToSend {
        draft_id: draft_id.to_owned(),
        account_id,
        email,
        follow_up_after_days: draft.follow_up_after_days,
    })
}

/// The plain text and the HTML side by side. Pictures put in the text (as
/// `data:` URIs, which many apps refuse to show) go along as inline parts the
/// HTML names by Content-ID.
fn styled_body(text: &str, html: &str, domain: &str) -> MultiPart {
    let (html, pictures) = pictures_as_parts(html, domain);
    let plain = SinglePart::plain(text.to_owned());
    if pictures.is_empty() {
        return MultiPart::alternative().singlepart(plain).singlepart(SinglePart::html(html));
    }
    let mut related = MultiPart::related().singlepart(SinglePart::html(html));
    for (content_id, content_type, bytes) in pictures {
        let content_type =
            ContentType::parse(&content_type).unwrap_or_else(|_| ContentType::parse("application/octet-stream").unwrap());
        related = related.singlepart(Attachment::new_inline(content_id).body(bytes, content_type));
    }
    MultiPart::alternative().singlepart(plain).multipart(related)
}

/// The HTML with each `src="data:image/...;base64,..."` turned into a `cid:`
/// link, and the pictures it took out: their Content-ID, type and bytes.
fn pictures_as_parts(html: &str, domain: &str) -> (String, Vec<(String, String, Vec<u8>)>) {
    use base64::Engine;
    const START: &str = "src=\"data:";
    let mut pictures = Vec::new();
    let mut result = String::with_capacity(html.len());
    let mut rest = html;
    while let Some(start) = rest.find(START) {
        let after = &rest[start + START.len()..];
        let Some(end) = after.find('"') else { break };
        let uri = &after[..end];
        let picture = uri.split_once(";base64,").and_then(|(content_type, data)| {
            let bytes = base64::engine::general_purpose::STANDARD.decode(data.trim()).ok()?;
            Some((content_type.to_owned(), bytes))
        });
        match picture {
            Some((content_type, bytes)) if content_type.starts_with("image/") => {
                let content_id = format!("{}@{domain}", Ulid::generate().to_string().to_lowercase());
                result.push_str(&rest[..start]);
                result.push_str(&format!("src=\"cid:{content_id}\""));
                pictures.push((content_id, content_type, bytes));
            }
            _ => result.push_str(&rest[..start + START.len() + end + 1]),
        }
        rest = &after[end + 1..];
    }
    result.push_str(rest);
    (result, pictures)
}

/// "Anna <anna@example.com>, marco@example.net" as separate people.
fn people(addresses: &str) -> Result<Vec<Mailbox>> {
    if addresses.trim().is_empty() {
        return Ok(Vec::new());
    }
    let people = Mailboxes::from_str(addresses.trim().trim_end_matches(','))
        .map_err(|_| anyhow!("Check the addresses: {addresses}"))?;
    Ok(people.into_iter().collect())
}

/// TLS from the start on port 465, STARTTLS on other ports. A server on this
/// computer (a bridge app, or a test server) gets STARTTLS when it offers it,
/// with the certificate it made itself, as the connection never leaves the computer.
pub async fn send_with_smtp(server: &MailServer, sign_in: SignIn, email: &Message) -> Result<()> {
    let host = server.smtp_host.as_str();
    let transport = if matches!(host, "localhost" | "127.0.0.1" | "::1") {
        let local_tls = TlsParameters::builder(host.to_owned())
            .dangerous_accept_invalid_certs(true)
            .build()?;
        AsyncSmtpTransport::<Tokio1Executor>::builder_dangerous(host).tls(Tls::Opportunistic(local_tls))
    } else if server.smtp_port == 465 {
        AsyncSmtpTransport::<Tokio1Executor>::relay(host)?
    } else {
        AsyncSmtpTransport::<Tokio1Executor>::starttls_relay(host)?
    };
    let (secret, mechanisms) = match sign_in {
        SignIn::Password(password) => (password, vec![Mechanism::Plain, Mechanism::Login]),
        SignIn::AccessToken(access_token) => (access_token, vec![Mechanism::Xoauth2]),
    };
    let transport = transport
        .port(server.smtp_port)
        .credentials(Credentials::new(server.sign_in_name.clone(), secret))
        .authentication(mechanisms)
        .timeout(Some(SMTP_TIMEOUT))
        .build();
    transport
        .send(email.clone())
        .await
        .map_err(|error| anyhow!("{host} didn't send it: {error}"))?;
    Ok(())
}

/// Keeps a copy in Sent, brings it back later if asked to follow up, and
/// takes the draft out of the outbox. Returns the sent message's id.
pub fn keep_sent_email(
    connection: &Connection,
    vault_folder: &Path,
    sent: &EmailToSend,
    now: &ZonedDateTime,
) -> Result<String> {
    let message_id = save_new_message(
        connection,
        vault_folder,
        NewMessage {
            account_id: &sent.account_id,
            mailbox: "sent",
            server_folder: None,
            server_uid: None,
            raw_message: &sent.email.formatted(),
            is_read: true,
        },
    )?;
    if sent.follow_up_after_days > 0 {
        let due_at = now.checked_add(sent.follow_up_after_days.days())?;
        connection.execute(
            "INSERT INTO follow_ups (message_id, due_at) VALUES (?1, ?2)",
            params![message_id, due_at.timestamp().as_second()],
        )?;
    }
    connection.execute("DELETE FROM drafts WHERE id = ?1", params![sent.draft_id])?;
    tick_off_todos_for_reply(connection, &message_id, now)?;
    Ok(message_id)
}

/// The draft goes back to being a draft, with what went wrong.
pub fn record_send_problem(connection: &Connection, draft_id: &str, problem: &str) -> Result<()> {
    connection.execute(
        "UPDATE drafts SET send_at = NULL, send_problem = ?2 WHERE id = ?1",
        params![draft_id, problem],
    )?;
    Ok(())
}

/// The server folder Sent mail is copied to, unless the provider keeps sent
/// mail itself (Gmail, Outlook and Proton Mail do).
pub fn sent_folder_to_copy_to(connection: &Connection, account_id: &str) -> Result<Option<String>> {
    Ok(connection
        .query_row(
            "SELECT server_folders.name FROM server_folders JOIN accounts ON accounts.id = server_folders.account_id
             WHERE account_id = ?1 AND mailbox = 'sent' AND accounts.provider NOT IN ('gmail', 'outlook', 'proton')",
            params![account_id],
            |row| row.get(0),
        )
        .optional()?)
}
