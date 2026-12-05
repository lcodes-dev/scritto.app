//! Brings in the mail Thunderbird keeps on this computer, in its Local Folders
//! (mail from POP accounts and what was archived locally). Mail of IMAP
//! accounts is on their servers and comes by adding the account.
//!
//! The mail goes into an archived account called Thunderbird: read-only,
//! grouped by year, out of the inbox. Importing again skips messages already
//! there, by their Message-ID.

use std::fs;
use std::path::{Path, PathBuf};

use anyhow::{Result, bail};
use rusqlite::{Connection, OptionalExtension, params};
use ulid::Ulid;

use crate::mail_store::{NewMessage, find_saved_message, save_new_message};

/// Where Thunderbird keeps its profiles on Linux (also as a Snap or Flatpak) and on the Mac.
const PROFILE_FOLDERS: [&str; 4] = [
    ".thunderbird",
    "snap/thunderbird/common/.thunderbird",
    ".var/app/org.mozilla.Thunderbird/.thunderbird",
    "Library/Thunderbird",
];

/// Thunderbird's own folders that hold nothing worth keeping.
const SKIPPED_FOLDERS: [&str; 3] = ["Trash", "Unsent Messages", "Drafts"];

/// Returns how many messages were added.
pub fn import_from_thunderbird(connection: &Connection, vault_folder: &Path, home_folder: &Path) -> Result<usize> {
    let mut mbox_files = Vec::new();
    for profile in find_profiles(home_folder) {
        find_mbox_files(&profile.join("Mail").join("Local Folders"), &mut mbox_files);
    }
    if mbox_files.is_empty() {
        bail!("Thunderbird has no mail in Local Folders on this computer.");
    }

    let account_id = thunderbird_account(connection)?;
    let mut added_count = 0;
    for mbox_file in mbox_files {
        let mailbox = if file_name(&mbox_file).eq_ignore_ascii_case("Sent") {
            "sent"
        } else {
            "archive"
        };
        let mbox = fs::read(&mbox_file)?;
        for raw_message in messages_in_mbox(&mbox) {
            if add_message(connection, vault_folder, &account_id, mailbox, &raw_message)? {
                added_count += 1;
            }
        }
    }
    Ok(added_count)
}

/// The folders named in profiles.ini, of every place Thunderbird may be installed.
fn find_profiles(home_folder: &Path) -> Vec<PathBuf> {
    let mut profiles = Vec::new();
    for profile_folder in PROFILE_FOLDERS {
        let base = home_folder.join(profile_folder);
        let Ok(profiles_ini) = fs::read_to_string(base.join("profiles.ini")) else {
            continue;
        };
        let mut is_relative = true;
        for line in profiles_ini.lines() {
            if let Some(value) = line.strip_prefix("IsRelative=") {
                is_relative = value.trim() == "1";
            }
            if let Some(path) = line.strip_prefix("Path=") {
                let path = path.trim();
                profiles.push(if is_relative {
                    base.join(path)
                } else {
                    PathBuf::from(path)
                });
                is_relative = true;
            }
        }
    }
    profiles
}

/// Folders are mbox files without an extension; subfolders are in "<name>.sbd".
fn find_mbox_files(folder: &Path, mbox_files: &mut Vec<PathBuf>) {
    let Ok(entries) = fs::read_dir(folder) else {
        return;
    };
    for entry in entries.flatten() {
        let path = entry.path();
        let name = file_name(&path);
        if path.is_dir() {
            if name.ends_with(".sbd") {
                find_mbox_files(&path, mbox_files);
            }
        } else if !name.contains('.') && !SKIPPED_FOLDERS.contains(&name.as_str()) {
            mbox_files.push(path);
        }
    }
}

fn file_name(path: &Path) -> String {
    path.file_name().unwrap_or_default().to_string_lossy().into_owned()
}

/// Each message starts after a "From " line. Lines of the message that
/// started with "From " were written with one more ">", which is taken away.
fn messages_in_mbox(mbox: &[u8]) -> Vec<Vec<u8>> {
    let mut messages: Vec<Vec<u8>> = Vec::new();
    let mut current: Option<Vec<u8>> = None;
    for line in mbox.split_inclusive(|byte| *byte == b'\n') {
        if line.starts_with(b"From ") {
            messages.extend(current.take());
            current = Some(Vec::new());
            continue;
        }
        let Some(message) = current.as_mut() else { continue };
        let quoted_from = line
            .iter()
            .position(|byte| *byte != b'>')
            .is_some_and(|start| start > 0 && line[start..].starts_with(b"From "));
        message.extend_from_slice(if quoted_from { &line[1..] } else { line });
    }
    messages.extend(current);
    messages
}

/// Returns false for a message that is already there.
fn add_message(
    connection: &Connection,
    vault_folder: &Path,
    account_id: &str,
    mailbox: &str,
    raw_message: &[u8],
) -> Result<bool> {
    let Some(parsed) = mail_parser::MessageParser::default().parse(raw_message) else {
        return Ok(false);
    };
    let message_id_header = parsed.message_id().unwrap_or_default();
    if find_saved_message(connection, account_id, message_id_header)?.is_some() {
        return Ok(false);
    }
    save_new_message(
        connection,
        vault_folder,
        NewMessage {
            account_id,
            mailbox,
            server_folder: None,
            server_uid: None,
            raw_message,
            is_read: true,
        },
    )?;
    Ok(true)
}

/// The archived account the imported mail goes into, made on the first import.
fn thunderbird_account(connection: &Connection) -> Result<String> {
    let known: Option<String> = connection
        .query_row("SELECT id FROM accounts WHERE provider = 'thunderbird'", [], |row| {
            row.get(0)
        })
        .optional()?;
    if let Some(account_id) = known {
        return Ok(account_id);
    }
    let account_id = Ulid::generate().to_string();
    connection.execute(
        "INSERT INTO accounts (id, email_address, display_name, provider, color, created_at, archived_at)
         VALUES (?1, 'Thunderbird', 'Thunderbird', 'thunderbird', '#8E4EC6', unixepoch(), unixepoch())",
        params![account_id],
    )?;
    Ok(account_id)
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn an_mbox_is_split_at_its_from_lines_and_quoted_from_lines_are_restored() {
        let mbox = b"From a@example.com Thu Dec  3 09:00:00 2026\nSubject: One\n\n>From the start\n>>From deeper\n\nFrom b@example.com Thu Dec  3 10:00:00 2026\nSubject: Two\n\nHi\n";
        let messages = messages_in_mbox(mbox);
        assert_eq!(messages.len(), 2);
        assert_eq!(
            String::from_utf8_lossy(&messages[0]),
            "Subject: One\n\nFrom the start\n>From deeper\n\n"
        );
        assert_eq!(String::from_utf8_lossy(&messages[1]), "Subject: Two\n\nHi\n");
    }
}
