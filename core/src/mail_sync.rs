//! Keeps one account in step with its IMAP server.
//!
//! A pass first sends the changes made in Scritto, then looks at every folder
//! that maps to a mailbox (Inbox, Sent, Trash, Spam, Archive) in two rounds:
//! first it notes which messages left each folder, then it saves new ones and
//! updates read states. Doing every folder's "left" round first means a
//! message moved on another device is found in its new folder in one pass.
//!
//! Messages are recognised across folders by their Message-ID header. A saved
//! message whose server copy is unknown (it left a folder, or Scritto moved
//! it) takes the place of the first copy found with the same Message-ID.

use std::collections::{HashMap, HashSet};

use anyhow::{Context, Result};
use async_imap::types::{Fetch, Flag, NameAttribute};
use futures::TryStreamExt;
use rusqlite::{Connection, OptionalExtension, params};

use crate::Scritto;
use crate::imap_connection::ImapSession;
use crate::mail_store::{NewMessage, find_saved_message, save_new_message};
use crate::user_actions::ChangeKind;

const HEADERS_PER_FETCH: usize = 200;
const MESSAGES_PER_FETCH: usize = 25;
const MOST_ATTEMPTS_PER_CHANGE: u32 = 5;

#[derive(Debug, Clone, PartialEq)]
pub struct ServerFolder {
    pub name: String,
    pub mailbox: &'static str,
    pub keeps_copies_of_other_folders: bool,
}

pub struct ServerAbilities {
    can_move: bool,
    can_report_changes: bool,
}

#[derive(Debug, Clone, Copy, Default, PartialEq)]
struct FolderState {
    uid_validity: u32,
    next_uid: u32,
    message_count: u32,
    highest_change_number: u64,
}

struct ChangedFolder {
    folder: ServerFolder,
    saved_state: FolderState,
    server_state: FolderState,
    server_uids: HashSet<u32>,
}

pub async fn read_server_abilities(session: &mut ImapSession) -> Result<ServerAbilities> {
    let capabilities = session.capabilities().await?;
    Ok(ServerAbilities {
        can_move: capabilities.has_str("MOVE"),
        can_report_changes: capabilities.has_str("CONDSTORE") || capabilities.has_str("QRESYNC"),
    })
}

/// One full pass: send local changes, then bring every folder up to date.
pub async fn sync_account(
    scritto: &Scritto,
    account_id: &str,
    session: &mut ImapSession,
    abilities: &ServerAbilities,
) -> Result<()> {
    let folders = find_folders_to_sync(session).await?;
    save_server_folders(&scritto.changes(), account_id, &folders)?;
    send_pending_changes(scritto, account_id, session, abilities).await?;

    let new_mail_requests = scritto.new_mail_requests();
    let mut changed_folders = Vec::new();
    for folder in folders {
        if let Some(changed_folder) = note_messages_that_left(scritto, account_id, session, abilities, folder).await? {
            changed_folders.push(changed_folder);
        }
    }
    for changed_folder in changed_folders {
        let finished =
            save_new_messages_and_read_states(scritto, account_id, session, abilities, changed_folder, new_mail_requests)
                .await?;
        if !finished {
            // The person asked for new mail: start again from the inbox, and
            // carry on with this folder after it.
            break;
        }
    }
    Ok(())
}

async fn find_folders_to_sync(session: &mut ImapSession) -> Result<Vec<ServerFolder>> {
    let names: Vec<_> = session.list(Some(""), Some("*")).await?.try_collect().await?;
    let mut folders: Vec<ServerFolder> = Vec::new();
    for name in &names {
        if name.attributes().contains(&NameAttribute::NoSelect) {
            continue;
        }
        let Some((mailbox, keeps_copies_of_other_folders)) = mailbox_of_folder(name.name(), name.attributes()) else {
            continue;
        };
        let replaces_known_folder = |known: &ServerFolder| {
            // A real Archive folder is better than Gmail-like All Mail.
            known.mailbox == mailbox && known.keeps_copies_of_other_folders && !keeps_copies_of_other_folders
        };
        folders.retain(|known| !replaces_known_folder(known));
        if !folders.iter().any(|known| known.mailbox == mailbox) {
            folders.push(ServerFolder {
                name: name.name().to_owned(),
                mailbox,
                keeps_copies_of_other_folders,
            });
        }
    }
    if !folders.iter().any(|folder| folder.mailbox == "archive") {
        session
            .create("Archive")
            .await
            .context("Couldn't create the Archive folder.")?;
        folders.push(ServerFolder {
            name: "Archive".to_owned(),
            mailbox: "archive",
            keeps_copies_of_other_folders: false,
        });
    }
    let order = ["inbox", "sent", "trash", "spam", "archive"];
    folders.sort_by_key(|folder| order.iter().position(|mailbox| *mailbox == folder.mailbox));
    Ok(folders)
}

/// The mailbox a server folder stands for, from its special-use attribute or
/// else its usual name, and whether it holds copies of other folders.
fn mailbox_of_folder(name: &str, attributes: &[NameAttribute]) -> Option<(&'static str, bool)> {
    if name.eq_ignore_ascii_case("INBOX") {
        return Some(("inbox", false));
    }
    for attribute in attributes {
        match attribute {
            NameAttribute::Sent => return Some(("sent", false)),
            NameAttribute::Trash => return Some(("trash", false)),
            NameAttribute::Junk => return Some(("spam", false)),
            NameAttribute::Archive => return Some(("archive", false)),
            NameAttribute::All => return Some(("archive", true)),
            _ => {}
        }
    }
    let last_part = name.rsplit(['/', '.']).next().unwrap_or(name).to_lowercase();
    match last_part.as_str() {
        "sent" | "sent messages" | "sent items" | "sent mail" => Some(("sent", false)),
        "trash" | "deleted messages" | "deleted items" | "bin" => Some(("trash", false)),
        "junk" | "spam" | "junk e-mail" | "junk email" => Some(("spam", false)),
        "archive" | "archives" => Some(("archive", false)),
        _ => None,
    }
}

fn save_server_folders(connection: &Connection, account_id: &str, folders: &[ServerFolder]) -> Result<()> {
    for folder in folders {
        connection.execute(
            "INSERT INTO server_folders (account_id, name, mailbox, keeps_copies_of_other_folders)
             VALUES (?1, ?2, ?3, ?4)
             ON CONFLICT (account_id, name) DO UPDATE SET mailbox = ?3, keeps_copies_of_other_folders = ?4",
            params![
                account_id,
                folder.name,
                folder.mailbox,
                folder.keeps_copies_of_other_folders
            ],
        )?;
    }
    let folder_names: Vec<&str> = folders.iter().map(|folder| folder.name.as_str()).collect();
    let mut statement = connection.prepare("SELECT name FROM server_folders WHERE account_id = ?1")?;
    let saved_names = statement
        .query_map(params![account_id], |row| row.get::<_, String>(0))?
        .collect::<rusqlite::Result<Vec<_>>>()?;
    for saved_name in saved_names.iter().filter(|name| !folder_names.contains(&name.as_str())) {
        connection.execute(
            "DELETE FROM server_folders WHERE account_id = ?1 AND name = ?2",
            params![account_id, saved_name],
        )?;
    }
    Ok(())
}

struct PendingChange {
    id: String,
    message_id: String,
    kind: ChangeKind,
    value_after: String,
    server_folder: Option<String>,
    server_uid: Option<u32>,
    message_id_header: String,
    attempts: u32,
}

async fn send_pending_changes(
    scritto: &Scritto,
    account_id: &str,
    session: &mut ImapSession,
    abilities: &ServerAbilities,
) -> Result<()> {
    let changes = read_waiting_changes(&scritto.changes(), account_id)?;
    for change in changes {
        let result = send_change(scritto, account_id, session, abilities, &change).await;
        if let Err(error) = &result {
            let refused_by_the_server = matches!(
                error.downcast_ref::<async_imap::error::Error>(),
                Some(async_imap::error::Error::No(_) | async_imap::error::Error::Bad(_))
            );
            if !refused_by_the_server {
                return result;
            }
        }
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
        "SELECT pending_changes.id, target, change_kind, value_after, server_folder, server_uid,
                message_id_header, attempts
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
                server_folder: row.get(4)?,
                server_uid: row.get(5)?,
                message_id_header: row.get(6)?,
                attempts: row.get(7)?,
            })
        })?
        .collect::<rusqlite::Result<Vec<_>>>()?;
    Ok(changes)
}

async fn send_change(
    scritto: &Scritto,
    account_id: &str,
    session: &mut ImapSession,
    abilities: &ServerAbilities,
    change: &PendingChange,
) -> Result<()> {
    // A message without a known server folder only exists in Scritto now.
    let Some(folder_name) = &change.server_folder else {
        return Ok(());
    };
    session.select(folder_name).await?;
    let Some(uid) = find_uid(session, change).await? else {
        return Ok(());
    };

    match change.kind {
        ChangeKind::SetRead => {
            let flag_change = if change.value_after == "true" {
                "+FLAGS.SILENT (\\Seen)"
            } else {
                "-FLAGS.SILENT (\\Seen)"
            };
            let _: Vec<_> = session
                .uid_store(uid.to_string(), flag_change)
                .await?
                .try_collect()
                .await?;
        }
        ChangeKind::MoveToMailbox => {
            let (target_folder, source_keeps_copies) =
                folder_for_move(&scritto.changes(), account_id, folder_name, &change.value_after)?;
            if target_folder == *folder_name {
                return Ok(());
            }
            if source_keeps_copies {
                // Copying out of Gmail's All Mail adds a label; moving would delete.
                session.uid_copy(uid.to_string(), &target_folder).await?;
            } else if abilities.can_move {
                session.uid_mv(uid.to_string(), &target_folder).await?;
            } else {
                session.uid_copy(uid.to_string(), &target_folder).await?;
                let _: Vec<_> = session
                    .uid_store(uid.to_string(), "+FLAGS.SILENT (\\Deleted)")
                    .await?
                    .try_collect()
                    .await?;
                let _: Vec<_> = session.expunge().await?.try_collect().await?;
            }
            scritto.changes().execute(
                "UPDATE messages SET server_folder = ?2, server_uid = NULL WHERE id = ?1",
                params![change.message_id, target_folder],
            )?;
        }
        _ => {}
    }
    Ok(())
}

async fn find_uid(session: &mut ImapSession, change: &PendingChange) -> Result<Option<u32>> {
    if let Some(uid) = change.server_uid {
        return Ok(Some(uid));
    }
    if change.message_id_header.is_empty() {
        return Ok(None);
    }
    let quoted_header = change.message_id_header.replace('\\', "\\\\").replace('"', "\\\"");
    let uids = session
        .uid_search(format!("HEADER Message-ID \"{quoted_header}\""))
        .await?;
    Ok(uids.into_iter().max())
}

fn folder_for_move(
    connection: &Connection,
    account_id: &str,
    source_folder: &str,
    target_mailbox: &str,
) -> Result<(String, bool)> {
    let target_folder: String = connection
        .query_row(
            "SELECT name FROM server_folders WHERE account_id = ?1 AND mailbox = ?2",
            params![account_id, target_mailbox],
            |row| row.get(0),
        )
        .with_context(|| format!("The server has no folder for {target_mailbox}."))?;
    let source_keeps_copies = connection
        .query_row(
            "SELECT keeps_copies_of_other_folders FROM server_folders WHERE account_id = ?1 AND name = ?2",
            params![account_id, source_folder],
            |row| row.get(0),
        )
        .optional()?
        .unwrap_or(false);
    Ok((target_folder, source_keeps_copies))
}

pub fn record_change_result(
    connection: &Connection,
    change_id: &str,
    attempts_before: u32,
    error: Option<anyhow::Error>,
) -> Result<()> {
    match error {
        None => connection.execute(
            "UPDATE pending_changes SET state = 'sent' WHERE id = ?1",
            params![change_id],
        )?,
        Some(error) => {
            let attempts = attempts_before + 1;
            let state = if attempts >= MOST_ATTEMPTS_PER_CHANGE {
                "failed"
            } else {
                "waiting"
            };
            connection.execute(
                "UPDATE pending_changes SET attempts = ?2, last_error = ?3, state = ?4 WHERE id = ?1",
                params![change_id, attempts, error.to_string(), state],
            )?
        }
    };
    Ok(())
}

/// Returns the folder for the second round, unless nothing changed in it.
async fn note_messages_that_left(
    scritto: &Scritto,
    account_id: &str,
    session: &mut ImapSession,
    abilities: &ServerAbilities,
    folder: ServerFolder,
) -> Result<Option<ChangedFolder>> {
    let selected = if abilities.can_report_changes {
        session.select_condstore(&folder.name).await?
    } else {
        session.select(&folder.name).await?
    };
    let server_state = FolderState {
        uid_validity: selected.uid_validity.unwrap_or_default(),
        next_uid: selected.uid_next.unwrap_or_default(),
        message_count: selected.exists,
        highest_change_number: selected.highest_modseq.unwrap_or_default(),
    };
    let saved_state = read_folder_state(&scritto.changes(), account_id, &folder.name)?;
    if abilities.can_report_changes && server_state == saved_state {
        return Ok(None);
    }
    if saved_state.uid_validity != server_state.uid_validity {
        // The server numbered the folder anew: find every message again.
        scritto.changes().execute(
            "UPDATE messages SET server_uid = NULL WHERE account_id = ?1 AND server_folder = ?2",
            params![account_id, folder.name],
        )?;
    }

    let server_uids = session.uid_search("ALL").await?;
    let known_uids = read_known_uids(&scritto.changes(), account_id, &folder.name)?;
    let messages_that_left: Vec<&String> = known_uids
        .iter()
        .filter(|(uid, _)| !server_uids.contains(uid))
        .map(|(_, message_id)| message_id)
        .collect();
    let connection = scritto.changes();
    for message_id in messages_that_left {
        // Mail that leaves the inbox elsewhere was archived (or is found in
        // its new folder below). Mail deleted on the server stays in Scritto.
        connection.execute(
            "UPDATE messages SET server_folder = NULL, server_uid = NULL,
                    mailbox = CASE WHEN mailbox = 'inbox' THEN 'archive' ELSE mailbox END
             WHERE id = ?1 AND NOT EXISTS (SELECT 1 FROM pending_changes
                                           WHERE target = ?1 AND state = 'waiting')",
            params![message_id],
        )?;
    }
    Ok(Some(ChangedFolder {
        folder,
        saved_state,
        server_state,
        server_uids,
    }))
}

async fn save_new_messages_and_read_states(
    scritto: &Scritto,
    account_id: &str,
    session: &mut ImapSession,
    abilities: &ServerAbilities,
    changed: ChangedFolder,
    new_mail_requests: u32,
) -> Result<bool> {
    let folder = &changed.folder;
    if abilities.can_report_changes {
        session.select_condstore(&folder.name).await?;
    } else {
        session.select(&folder.name).await?;
    }

    let known_uids = read_known_uids(&scritto.changes(), account_id, &folder.name)?;
    let mut new_uids: Vec<u32> = changed
        .server_uids
        .iter()
        .copied()
        .filter(|uid| !known_uids.contains_key(uid))
        .collect();
    new_uids.sort_unstable_by(|a, b| b.cmp(a));

    for uids in new_uids.chunks(HEADERS_PER_FETCH) {
        let headers = fetch(session, uids, "(UID FLAGS ENVELOPE)").await?;
        let uids_to_download = place_known_messages(&scritto.changes(), account_id, folder, &headers)?;
        for uids in uids_to_download.chunks(MESSAGES_PER_FETCH) {
            let messages = fetch(session, uids, "(UID FLAGS BODY.PEEK[])").await?;
            save_downloaded_messages(scritto, account_id, folder, &messages)?;
            scritto.announce_change();
        }
        // The folder's state is not saved, so the next pass fetches the rest.
        if folder.mailbox != "inbox" && scritto.new_mail_requests() != new_mail_requests {
            return Ok(false);
        }
    }

    if changed.server_state.message_count > 0 {
        let saved = changed.saved_state;
        let only_changes = abilities.can_report_changes
            && saved.uid_validity == changed.server_state.uid_validity
            && saved.highest_change_number > 0;
        let query = if only_changes {
            format!("(UID FLAGS) (CHANGEDSINCE {})", saved.highest_change_number)
        } else {
            "(UID FLAGS)".to_owned()
        };
        let flags: Vec<Fetch> = session.uid_fetch("1:*", query).await?.try_collect().await?;
        save_read_states(&scritto.changes(), account_id, &folder.name, &flags)?;
    }

    save_folder_state(&scritto.changes(), account_id, &folder.name, changed.server_state)?;
    scritto.announce_change();
    Ok(true)
}

async fn fetch(session: &mut ImapSession, uids: &[u32], query: &str) -> Result<Vec<Fetch>> {
    let uid_set = uids.iter().map(u32::to_string).collect::<Vec<_>>().join(",");
    Ok(session.uid_fetch(uid_set, query).await?.try_collect().await?)
}

/// Gives saved messages whose server copy was unknown their place in this
/// folder, and returns the UIDs of messages that still need downloading.
fn place_known_messages(
    connection: &Connection,
    account_id: &str,
    folder: &ServerFolder,
    headers: &[Fetch],
) -> Result<Vec<u32>> {
    let mut uids_to_download = Vec::new();
    for fetched in headers {
        let Some(uid) = fetched.uid else { continue };
        if fetched.flags().any(|flag| flag == Flag::Draft) {
            continue;
        }
        let message_id_header = fetched
            .envelope()
            .and_then(|envelope| envelope.message_id.as_ref())
            .map(|id| {
                String::from_utf8_lossy(id)
                    .trim()
                    .trim_start_matches('<')
                    .trim_end_matches('>')
                    .to_owned()
            })
            .unwrap_or_default();
        let Some(message_id) = find_saved_message(connection, account_id, &message_id_header)? else {
            uids_to_download.push(uid);
            continue;
        };
        let follows_the_server = !folder.keeps_copies_of_other_folders;
        connection.execute(
            "UPDATE messages SET server_folder = ?2, server_uid = ?3,
                    mailbox = CASE WHEN ?4 AND NOT EXISTS (SELECT 1 FROM pending_changes
                                                           WHERE target = ?1 AND state = 'waiting')
                                   THEN ?5 ELSE mailbox END
             WHERE id = ?1 AND server_uid IS NULL",
            params![message_id, folder.name, uid, follows_the_server, folder.mailbox],
        )?;
    }
    Ok(uids_to_download)
}

fn save_downloaded_messages(
    scritto: &Scritto,
    account_id: &str,
    folder: &ServerFolder,
    messages: &[Fetch],
) -> Result<()> {
    let mut connection = scritto.changes();
    let transaction = connection.transaction()?;
    for fetched in messages {
        let (Some(uid), Some(raw_message)) = (fetched.uid, fetched.body()) else {
            continue;
        };
        save_new_message(
            &transaction,
            &scritto.vault_folder,
            NewMessage {
                account_id,
                mailbox: folder.mailbox,
                server_folder: Some(&folder.name),
                server_uid: Some(uid),
                raw_message,
                is_read: fetched.flags().any(|flag| flag == Flag::Seen),
            },
        )?;
    }
    transaction.commit()?;
    Ok(())
}

fn save_read_states(connection: &Connection, account_id: &str, folder_name: &str, flags: &[Fetch]) -> Result<()> {
    let mut statement = connection.prepare_cached(
        "UPDATE messages SET is_read = ?4
         WHERE account_id = ?1 AND server_folder = ?2 AND server_uid = ?3 AND is_read != ?4
           AND NOT EXISTS (SELECT 1 FROM pending_changes WHERE target = messages.id AND state = 'waiting')",
    )?;
    for fetched in flags {
        let Some(uid) = fetched.uid else { continue };
        let is_read = fetched.flags().any(|flag| flag == Flag::Seen);
        statement.execute(params![account_id, folder_name, uid, is_read])?;
    }
    Ok(())
}

fn read_known_uids(connection: &Connection, account_id: &str, folder_name: &str) -> Result<HashMap<u32, String>> {
    let mut statement = connection.prepare(
        "SELECT server_uid, id FROM messages
         WHERE account_id = ?1 AND server_folder = ?2 AND server_uid IS NOT NULL",
    )?;
    let known_uids = statement
        .query_map(params![account_id, folder_name], |row| Ok((row.get(0)?, row.get(1)?)))?
        .collect::<rusqlite::Result<HashMap<_, _>>>()?;
    Ok(known_uids)
}

fn read_folder_state(connection: &Connection, account_id: &str, folder_name: &str) -> Result<FolderState> {
    Ok(connection.query_row(
        "SELECT uid_validity, next_uid, message_count, highest_change_number FROM server_folders
         WHERE account_id = ?1 AND name = ?2",
        params![account_id, folder_name],
        |row| {
            Ok(FolderState {
                uid_validity: row.get(0)?,
                next_uid: row.get(1)?,
                message_count: row.get(2)?,
                highest_change_number: row.get::<_, i64>(3)? as u64,
            })
        },
    )?)
}

fn save_folder_state(connection: &Connection, account_id: &str, folder_name: &str, state: FolderState) -> Result<()> {
    connection.execute(
        "UPDATE server_folders SET uid_validity = ?3, next_uid = ?4, message_count = ?5, highest_change_number = ?6
         WHERE account_id = ?1 AND name = ?2",
        params![
            account_id,
            folder_name,
            state.uid_validity,
            state.next_uid,
            state.message_count,
            state.highest_change_number as i64
        ],
    )?;
    Ok(())
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn folders_are_recognised_by_special_use_or_by_their_usual_names() {
        assert_eq!(mailbox_of_folder("INBOX", &[]), Some(("inbox", false)));
        assert_eq!(
            mailbox_of_folder("[Gmail]/All Mail", &[NameAttribute::All]),
            Some(("archive", true))
        );
        assert_eq!(mailbox_of_folder("Deleted Messages", &[]), Some(("trash", false)));
        assert_eq!(mailbox_of_folder("INBOX.Sent Items", &[]), Some(("sent", false)));
        assert_eq!(mailbox_of_folder("Junk Email", &[]), Some(("spam", false)));
        assert_eq!(mailbox_of_folder("Receipts", &[]), None);
    }
}
