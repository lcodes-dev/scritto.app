//! Keeps a Fastmail account in step with its JMAP server.
//!
//! A pass sends the changes made in Scritto, then asks what changed since the
//! email state saved last time. The first pass, or one where the server can no
//! longer tell, looks at every email in the mailboxes Scritto shows. A message
//! moved elsewhere is an update on the same email, so it is found by its id.

use std::collections::HashMap;

use anyhow::{Context, Result};
use rusqlite::{Connection, OptionalExtension, params};
use serde_json::{Value, json};

use crate::Scritto;
use crate::jmap::JmapClient;
use crate::mail_store::{NewMessage, find_saved_message, save_new_message};
use crate::mail_sync::record_change_result;
use crate::user_actions::ChangeKind;

const EMAILS_PER_QUERY: usize = 500;
const EMAILS_PER_GET: usize = 50;
const EMAIL_PROPERTIES: [&str; 5] = ["id", "blobId", "mailboxIds", "keywords", "messageId"];
const MAILBOX_ORDER: [&str; 5] = ["inbox", "sent", "trash", "spam", "archive"];

/// Server mailbox ids by Scritto mailbox ("inbox", "archive", ...).
type ServerMailboxes = HashMap<&'static str, String>;

pub async fn sync_account(scritto: &Scritto, account_id: &str, client: &JmapClient) -> Result<()> {
    let mailboxes = find_mailboxes(client).await?;
    save_server_mailboxes(&scritto.changes(), account_id, &mailboxes)?;
    send_pending_changes(scritto, account_id, client, &mailboxes).await?;

    let saved_state = read_email_state(&scritto.changes(), account_id)?;
    let new_state = match changed_email_ids(client, &saved_state).await? {
        Some((changed_ids, destroyed_ids, new_state)) => {
            note_destroyed_emails(&scritto.changes(), account_id, &destroyed_ids)?;
            save_emails(scritto, account_id, client, &mailboxes, &changed_ids).await?;
            new_state
        }
        None => {
            let state_before_looking = client.call("Email/get", json!({ "ids": [] })).await?["state"].clone();
            let all_ids = every_email_id(client, &mailboxes).await?;
            save_emails(scritto, account_id, client, &mailboxes, &all_ids).await?;
            state_before_looking.as_str().unwrap_or_default().to_owned()
        }
    };
    scritto.changes().execute(
        "UPDATE accounts SET jmap_email_state = ?2 WHERE id = ?1",
        params![account_id, new_state],
    )?;
    scritto.announce_change();
    Ok(())
}

async fn find_mailboxes(client: &JmapClient) -> Result<ServerMailboxes> {
    let answer = client.call("Mailbox/get", json!({ "ids": null })).await?;
    let mut mailboxes = ServerMailboxes::new();
    for server_mailbox in answer["list"].as_array().into_iter().flatten() {
        let role = server_mailbox["role"].as_str().unwrap_or_default();
        let mailbox = match role {
            "junk" => "spam",
            other => match MAILBOX_ORDER.iter().find(|mailbox| **mailbox == other) {
                Some(mailbox) => mailbox,
                None => continue,
            },
        };
        let id = server_mailbox["id"].as_str().unwrap_or_default().to_owned();
        mailboxes.entry(mailbox).or_insert(id);
    }
    if !mailboxes.contains_key("archive") {
        let created = client
            .call(
                "Mailbox/set",
                json!({ "create": { "archive": { "name": "Archive", "role": "archive" } } }),
            )
            .await?;
        let id = created["created"]["archive"]["id"]
            .as_str()
            .context("Couldn't create the Archive mailbox.")?;
        mailboxes.insert("archive", id.to_owned());
    }
    Ok(mailboxes)
}

/// Kept as server folders named by mailbox id, like an IMAP account's folders.
fn save_server_mailboxes(connection: &Connection, account_id: &str, mailboxes: &ServerMailboxes) -> Result<()> {
    connection.execute("DELETE FROM server_folders WHERE account_id = ?1", params![account_id])?;
    for (mailbox, id) in mailboxes {
        connection.execute(
            "INSERT INTO server_folders (account_id, name, mailbox) VALUES (?1, ?2, ?3)",
            params![account_id, id, mailbox],
        )?;
    }
    Ok(())
}

struct PendingChange {
    id: String,
    message_id: String,
    kind: ChangeKind,
    value_after: String,
    server_email_id: Option<String>,
    message_id_header: String,
    attempts: u32,
}

async fn send_pending_changes(
    scritto: &Scritto,
    account_id: &str,
    client: &JmapClient,
    mailboxes: &ServerMailboxes,
) -> Result<()> {
    let changes = read_waiting_changes(&scritto.changes(), account_id)?;
    for change in changes {
        let result = send_change(scritto, client, mailboxes, &change).await;
        record_change_result(&scritto.changes(), &change.id, change.attempts, result.err())?;
    }
    scritto.changes().execute(
        "DELETE FROM pending_changes WHERE state != 'waiting' AND created_at < unixepoch() - 86400",
        [],
    )?;
    Ok(())
}

fn read_waiting_changes(connection: &Connection, account_id: &str) -> Result<Vec<PendingChange>> {
    let mut statement = connection.prepare(
        "SELECT pending_changes.id, target, change_kind, value_after, server_email_id, message_id_header, attempts
         FROM pending_changes JOIN messages ON messages.id = pending_changes.target
         WHERE state = 'waiting' AND messages.account_id = ?1
         ORDER BY pending_changes.id",
    )?;
    let changes = statement
        .query_map(params![account_id], |row| {
            Ok(PendingChange {
                id: row.get(0)?,
                message_id: row.get(1)?,
                kind: row.get(2)?,
                value_after: row.get(3)?,
                server_email_id: row.get(4)?,
                message_id_header: row.get(5)?,
                attempts: row.get(6)?,
            })
        })?
        .collect::<rusqlite::Result<Vec<_>>>()?;
    Ok(changes)
}

async fn send_change(
    scritto: &Scritto,
    client: &JmapClient,
    mailboxes: &ServerMailboxes,
    change: &PendingChange,
) -> Result<()> {
    let update = match change.kind {
        ChangeKind::SetRead => json!({ "keywords/$seen": (change.value_after == "true").then_some(true) }),
        ChangeKind::MoveToMailbox => {
            let target = mailboxes
                .get(change.value_after.as_str())
                .with_context(|| format!("The server has no mailbox for {}.", change.value_after))?;
            json!({ "mailboxIds": { target: true } })
        }
        _ => return Ok(()),
    };
    let Some(email_id) = find_email_id(scritto, client, change).await? else {
        return Ok(());
    };
    let answer = client
        .call("Email/set", json!({ "update": { email_id.clone(): update } }))
        .await?;
    if let Some(refusal) = answer["notUpdated"][&email_id]["type"].as_str() {
        anyhow::bail!("The server refused the change: {refusal}");
    }
    Ok(())
}

/// A message sent from Scritto is only known by its Message-ID until the next pass.
async fn find_email_id(scritto: &Scritto, client: &JmapClient, change: &PendingChange) -> Result<Option<String>> {
    if let Some(email_id) = &change.server_email_id {
        return Ok(Some(email_id.clone()));
    }
    if change.message_id_header.is_empty() {
        return Ok(None);
    }
    let answer = client
        .call(
            "Email/query",
            json!({ "filter": { "header": ["Message-ID", format!("<{}>", change.message_id_header)] } }),
        )
        .await?;
    let Some(email_id) = answer["ids"][0].as_str() else {
        return Ok(None);
    };
    scritto.changes().execute(
        "UPDATE messages SET server_email_id = ?2 WHERE id = ?1",
        params![change.message_id, email_id],
    )?;
    Ok(Some(email_id.to_owned()))
}

/// The emails created or updated since the saved state, the ones destroyed,
/// and the new state. None when there is no saved state or the server can't tell.
async fn changed_email_ids(
    client: &JmapClient,
    saved_state: &str,
) -> Result<Option<(Vec<String>, Vec<String>, String)>> {
    if saved_state.is_empty() {
        return Ok(None);
    }
    let mut state = saved_state.to_owned();
    let mut changed_ids = Vec::new();
    let mut destroyed_ids = Vec::new();
    loop {
        let Ok(answer) = client.call("Email/changes", json!({ "sinceState": state })).await else {
            return Ok(None);
        };
        changed_ids.extend(texts(&answer["created"]));
        changed_ids.extend(texts(&answer["updated"]));
        destroyed_ids.extend(texts(&answer["destroyed"]));
        state = answer["newState"].as_str().unwrap_or_default().to_owned();
        if answer["hasMoreChanges"] != true {
            return Ok(Some((changed_ids, destroyed_ids, state)));
        }
    }
}

async fn every_email_id(client: &JmapClient, mailboxes: &ServerMailboxes) -> Result<Vec<String>> {
    let in_any_mailbox: Vec<Value> = mailboxes.values().map(|id| json!({ "inMailbox": id })).collect();
    let mut email_ids = Vec::new();
    loop {
        let answer = client
            .call(
                "Email/query",
                json!({
                    "filter": { "operator": "OR", "conditions": in_any_mailbox },
                    "sort": [{ "property": "receivedAt", "isAscending": false }],
                    "position": email_ids.len(),
                    "limit": EMAILS_PER_QUERY,
                }),
            )
            .await?;
        let page = texts(&answer["ids"]);
        let is_last_page = page.len() < EMAILS_PER_QUERY;
        email_ids.extend(page);
        if is_last_page {
            return Ok(email_ids);
        }
    }
}

/// Mail deleted on the server stays in Scritto; if it was in the inbox, it is archived.
fn note_destroyed_emails(connection: &Connection, account_id: &str, destroyed_ids: &[String]) -> Result<()> {
    for email_id in destroyed_ids {
        connection.execute(
            "UPDATE messages SET server_email_id = NULL,
                    mailbox = CASE WHEN mailbox = 'inbox' THEN 'archive' ELSE mailbox END
             WHERE account_id = ?1 AND server_email_id = ?2
               AND NOT EXISTS (SELECT 1 FROM pending_changes WHERE target = messages.id AND state = 'waiting')",
            params![account_id, email_id],
        )?;
    }
    Ok(())
}

async fn save_emails(
    scritto: &Scritto,
    account_id: &str,
    client: &JmapClient,
    mailboxes: &ServerMailboxes,
    email_ids: &[String],
) -> Result<()> {
    for email_ids in email_ids.chunks(EMAILS_PER_GET) {
        let answer = client
            .call("Email/get", json!({ "ids": email_ids, "properties": EMAIL_PROPERTIES }))
            .await?;
        for email in answer["list"].as_array().into_iter().flatten() {
            save_email(scritto, account_id, client, mailboxes, email).await?;
        }
        scritto.announce_change();
    }
    Ok(())
}

/// Updates the mailbox and read state of a known message, or downloads a new one.
async fn save_email(
    scritto: &Scritto,
    account_id: &str,
    client: &JmapClient,
    mailboxes: &ServerMailboxes,
    email: &Value,
) -> Result<()> {
    let keywords = &email["keywords"];
    if keywords["$draft"] == true {
        return Ok(());
    }
    let email_id = email["id"].as_str().unwrap_or_default();
    let is_read = keywords["$seen"] == true;
    let Some(mailbox) = mailbox_of_email(mailboxes, &email["mailboxIds"]) else {
        return Ok(());
    };

    let message_id_header = email["messageId"][0].as_str().unwrap_or_default();
    let known_message_id = find_known_message(&scritto.changes(), account_id, email_id, message_id_header)?;
    if let Some(message_id) = known_message_id {
        scritto.changes().execute(
            "UPDATE messages SET server_email_id = ?2, mailbox = ?3, is_read = ?4
             WHERE id = ?1
               AND NOT EXISTS (SELECT 1 FROM pending_changes WHERE target = ?1 AND state = 'waiting')",
            params![message_id, email_id, mailbox, is_read],
        )?;
        return Ok(());
    }

    let blob_id = email["blobId"].as_str().unwrap_or_default();
    let raw_message = client.download_message(blob_id).await?;
    let connection = scritto.changes();
    let message_id = save_new_message(
        &connection,
        &scritto.vault_folder,
        NewMessage {
            account_id,
            mailbox,
            server_folder: None,
            server_uid: None,
            raw_message: &raw_message,
            is_read,
        },
    )?;
    connection.execute(
        "UPDATE messages SET server_email_id = ?2 WHERE id = ?1",
        params![message_id, email_id],
    )?;
    Ok(())
}

/// By the server's email id, or by Message-ID for mail Scritto sent itself.
fn find_known_message(
    connection: &Connection,
    account_id: &str,
    email_id: &str,
    message_id_header: &str,
) -> Result<Option<String>> {
    let by_email_id = connection
        .query_row(
            "SELECT id FROM messages WHERE account_id = ?1 AND server_email_id = ?2",
            params![account_id, email_id],
            |row| row.get(0),
        )
        .optional()?;
    match by_email_id {
        Some(message_id) => Ok(Some(message_id)),
        None => find_saved_message(connection, account_id, message_id_header),
    }
}

/// An email can be in several mailboxes; the inbox wins, then Sent, Trash,
/// Spam and Archive. Mail only in other mailboxes counts as archived.
fn mailbox_of_email(mailboxes: &ServerMailboxes, mailbox_ids: &Value) -> Option<&'static str> {
    let has_any_mailbox = mailbox_ids.as_object().is_some_and(|ids| !ids.is_empty());
    MAILBOX_ORDER
        .into_iter()
        .find(|mailbox| {
            mailboxes
                .get(mailbox)
                .is_some_and(|id| mailbox_ids[id.as_str()] == true)
        })
        .or(has_any_mailbox.then_some("archive"))
}

fn read_email_state(connection: &Connection, account_id: &str) -> Result<String> {
    Ok(connection.query_row(
        "SELECT jmap_email_state FROM accounts WHERE id = ?1",
        params![account_id],
        |row| row.get(0),
    )?)
}

fn texts(list: &Value) -> Vec<String> {
    list.as_array()
        .into_iter()
        .flatten()
        .filter_map(|item| item.as_str().map(str::to_owned))
        .collect()
}

/// Sends through the server: the email goes into Sent first, then is submitted.
/// If the server won't send it, the copy in Sent is taken away again.
pub async fn send_email(client: &JmapClient, email: &lettre::Message) -> Result<()> {
    let envelope = email.envelope();
    let sender = envelope.from().context("The email has no sender.")?.to_string();
    let recipients: Vec<Value> = envelope
        .to()
        .iter()
        .map(|to| json!({ "email": to.to_string() }))
        .collect();

    let identities = client.call("Identity/get", json!({ "ids": null })).await?;
    let identity_list = identities["list"].as_array().cloned().unwrap_or_default();
    let identity = identity_list
        .iter()
        .find(|identity| {
            identity["email"]
                .as_str()
                .is_some_and(|email| email.eq_ignore_ascii_case(&sender))
        })
        .or(identity_list.first())
        .context("The server has no address to send from.")?;

    let mailboxes = find_mailboxes(client).await?;
    let sent_mailbox = mailboxes.get("sent").context("The server has no Sent mailbox.")?;
    let blob_id = client.upload_message(email.formatted()).await?;
    let imported = client
        .call(
            "Email/import",
            json!({ "emails": { "sent": {
                "blobId": blob_id,
                "mailboxIds": { sent_mailbox: true },
                "keywords": { "$seen": true },
            } } }),
        )
        .await?;
    let email_id = imported["created"]["sent"]["id"]
        .as_str()
        .context("The server didn't keep the email.")?;

    let submitted = client
        .call(
            "EmailSubmission/set",
            json!({ "create": { "send": {
                "identityId": identity["id"],
                "emailId": email_id,
                "envelope": { "mailFrom": { "email": sender }, "rcptTo": recipients },
            } } }),
        )
        .await?;
    if let Some(refusal) = submitted["notCreated"]["send"].as_object() {
        client.call("Email/set", json!({ "destroy": [email_id] })).await?;
        let reason = refusal
            .get("description")
            .or(refusal.get("type"))
            .and_then(Value::as_str);
        anyhow::bail!("The server didn't send it: {}", reason.unwrap_or("unknown reason"));
    }
    Ok(())
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn the_inbox_wins_over_other_mailboxes_and_other_mailboxes_count_as_archived() {
        let mailboxes = ServerMailboxes::from([("inbox", "m1".to_owned()), ("archive", "m5".to_owned())]);
        assert_eq!(
            mailbox_of_email(&mailboxes, &json!({ "m5": true, "m1": true })),
            Some("inbox")
        );
        assert_eq!(
            mailbox_of_email(&mailboxes, &json!({ "receipts": true })),
            Some("archive")
        );
        assert_eq!(mailbox_of_email(&mailboxes, &json!({})), None);
    }
}
