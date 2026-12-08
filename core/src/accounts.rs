use anyhow::{Result, bail};
use rusqlite::{Connection, OptionalExtension, params};
use serde::Deserialize;
use ts_rs::TS;
use ulid::Ulid;

use crate::browser_sign_in::BrowserSignInProvider;
use crate::jmap::FASTMAIL_SESSION_ADDRESS;

const ACCOUNT_COLORS: [&str; 6] = ["#2F6BFF", "#E5484D", "#30A46C", "#F76B15", "#8E4EC6", "#12A594"];

/// What the person types to add an iCloud, Fastmail or other IMAP account.
#[derive(Debug, Clone, PartialEq, Deserialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct NewPasswordAccount {
    /// "icloud", "fastmail", "proton" or "imap".
    pub provider: String,
    pub email_address: String,
    /// For Fastmail, an API token.
    pub password: String,
    /// Only for "imap".
    pub imap_host: String,
    pub imap_port: u16,
    /// Only for "imap".
    pub smtp_host: String,
    pub smtp_port: u16,
}

/// Where an account's mail is and how to sign in to it.
#[derive(Debug, Clone, PartialEq)]
pub struct MailServer {
    pub provider: String,
    pub email_address: String,
    pub imap_host: String,
    pub imap_port: u16,
    pub smtp_host: String,
    pub smtp_port: u16,
    pub sign_in_name: String,
    /// Only for accounts that sync over JMAP instead of IMAP and SMTP.
    pub jmap_session_address: String,
}

impl MailServer {
    pub fn for_new_account(new_account: &NewPasswordAccount) -> Result<MailServer> {
        let email_address = new_account.email_address.trim().to_owned();
        if !email_address.contains('@') {
            bail!("Please type the whole email address.");
        }
        let ((imap_host, imap_port), (smtp_host, smtp_port)) = match new_account.provider.as_str() {
            "icloud" => (("imap.mail.me.com", 993), ("smtp.mail.me.com", 587)),
            "fastmail" => (("", 0), ("", 0)),
            // Proton Mail Bridge, running on this computer with its usual ports.
            "proton" => (("127.0.0.1", 1143), ("127.0.0.1", 1025)),
            "imap" if new_account.imap_host.trim().is_empty() => bail!("Please type the IMAP server."),
            "imap" if new_account.smtp_host.trim().is_empty() => bail!("Please type the SMTP server."),
            "imap" => (
                (new_account.imap_host.trim(), new_account.imap_port),
                (new_account.smtp_host.trim(), new_account.smtp_port),
            ),
            other => bail!("unknown provider {other:?}"),
        };
        Ok(MailServer {
            provider: new_account.provider.clone(),
            sign_in_name: email_address.clone(),
            email_address,
            imap_host: imap_host.to_owned(),
            imap_port,
            smtp_host: smtp_host.to_owned(),
            smtp_port,
            jmap_session_address: match new_account.provider.as_str() {
                "fastmail" => FASTMAIL_SESSION_ADDRESS.to_owned(),
                _ => String::new(),
            },
        })
    }

    pub fn signed_in_in_browser(provider: &BrowserSignInProvider, email_address: &str) -> MailServer {
        MailServer {
            provider: provider.provider.to_owned(),
            email_address: email_address.to_owned(),
            imap_host: provider.imap_host.to_owned(),
            imap_port: 993,
            smtp_host: provider.smtp_host.to_owned(),
            smtp_port: provider.smtp_port,
            sign_in_name: email_address.to_owned(),
            jmap_session_address: String::new(),
        }
    }
}

/// The account already in Scritto for this address and provider, archived or not.
pub fn find_account(connection: &Connection, email_address: &str, provider: &str) -> Result<Option<String>> {
    Ok(connection
        .query_row(
            "SELECT id FROM accounts WHERE email_address = ?1 COLLATE NOCASE AND provider = ?2",
            params![email_address, provider],
            |row| row.get(0),
        )
        .optional()?)
}

/// How the person signs in to the account again: "browser" (Gmail,
/// Outlook), "password" (iCloud, Fastmail, Proton, IMAP), or "" for mail
/// that never syncs (demo, Thunderbird).
pub fn sign_in_kind(provider: &str) -> &'static str {
    match provider {
        "gmail" | "outlook" => "browser",
        "icloud" | "fastmail" | "proton" | "imap" => "password",
        _ => "",
    }
}

/// Deletes the account and all its mail from this computer; returns the
/// vault files of its messages, for the caller to delete once committed.
pub fn remove_account(connection: &mut Connection, account_id: &str) -> Result<Vec<String>> {
    let transaction = connection.transaction()?;
    let raw_message_files = {
        let mut statement = transaction.prepare("SELECT raw_message_file FROM messages WHERE account_id = ?1")?;
        statement
            .query_map(params![account_id], |row| row.get(0))?
            .collect::<rusqlite::Result<Vec<String>>>()?
    };
    let of_its_messages = "IN (SELECT id FROM messages WHERE account_id = ?1)";
    transaction.execute(
        &format!("DELETE FROM message_search WHERE message_id {of_its_messages}"),
        params![account_id],
    )?;
    transaction.execute(
        &format!("DELETE FROM pending_changes WHERE target {of_its_messages}"),
        params![account_id],
    )?;
    transaction.execute(
        "DELETE FROM conversation_message_ids WHERE account_id = ?1",
        params![account_id],
    )?;
    // Messages, folders, sender addresses with their drafts and AI permissions go with it.
    transaction.execute("DELETE FROM accounts WHERE id = ?1", params![account_id])?;
    transaction.execute("DELETE FROM conversations WHERE account_id = ?1", params![account_id])?;
    transaction.commit()?;
    Ok(raw_message_files)
}

/// After signing in again: the account syncs again, its problem cleared.
pub fn bring_back_account(connection: &Connection, account_id: &str) -> Result<()> {
    connection.execute(
        "UPDATE accounts SET archived_at = NULL, sync_problem = '' WHERE id = ?1",
        params![account_id],
    )?;
    Ok(())
}

pub fn insert_account(connection: &Connection, server: &MailServer) -> Result<String> {
    let already_added: bool = connection.query_row(
        "SELECT count(*) > 0 FROM accounts WHERE email_address = ?1 AND provider != 'demo'",
        params![server.email_address],
        |row| row.get(0),
    )?;
    if already_added {
        bail!("{} is already in Scritto.", server.email_address);
    }
    let account_count: i64 = connection.query_row("SELECT count(*) FROM accounts", [], |row| row.get(0))?;
    let account_id = Ulid::generate().to_string();
    connection.execute(
        "INSERT INTO accounts (id, email_address, display_name, provider, imap_host, imap_port, smtp_host, smtp_port,
                               sign_in_name, color, jmap_session_address, created_at)
         VALUES (?1, ?2, ?2, ?3, ?4, ?5, ?6, ?7, ?8, ?9, ?10, unixepoch())",
        params![
            account_id,
            server.email_address,
            server.provider,
            server.imap_host,
            server.imap_port,
            server.smtp_host,
            server.smtp_port,
            server.sign_in_name,
            ACCOUNT_COLORS[account_count as usize % ACCOUNT_COLORS.len()],
            server.jmap_session_address
        ],
    )?;
    add_own_sender_address(connection, &account_id)?;
    Ok(account_id)
}

/// The account's own address is the sender address with the account's id.
pub fn add_own_sender_address(connection: &Connection, account_id: &str) -> Result<()> {
    connection.execute(
        "INSERT INTO sender_addresses (id, account_id, email_address, display_name)
         SELECT id, id, email_address, '' FROM accounts WHERE id = ?1",
        params![account_id],
    )?;
    Ok(())
}

pub fn read_mail_server(connection: &Connection, account_id: &str) -> Result<MailServer> {
    Ok(connection.query_row(
        "SELECT provider, email_address, imap_host, imap_port, smtp_host, smtp_port, sign_in_name,
                jmap_session_address
         FROM accounts WHERE id = ?1",
        params![account_id],
        |row| {
            Ok(MailServer {
                provider: row.get(0)?,
                email_address: row.get(1)?,
                imap_host: row.get(2)?,
                imap_port: row.get(3)?,
                smtp_host: row.get(4)?,
                smtp_port: row.get(5)?,
                sign_in_name: row.get(6)?,
                jmap_session_address: row.get(7)?,
            })
        },
    )?)
}

/// An SQL condition on a row called `conversations`: its account still syncs.
pub const NOT_IN_AN_ARCHIVED_ACCOUNT: &str =
    "conversations.account_id NOT IN (SELECT id FROM accounts WHERE archived_at IS NOT NULL)";

pub fn accounts_to_sync(connection: &Connection) -> Result<Vec<String>> {
    let mut statement = connection
        .prepare(
            "SELECT id FROM accounts WHERE provider != 'demo' AND archived_at IS NULL AND sync_paused = 0
             ORDER BY created_at",
        )?;
    let account_ids = statement
        .query_map([], |row| row.get(0))?
        .collect::<rusqlite::Result<Vec<String>>>()?;
    Ok(account_ids)
}

/// Pauses syncing the account, or resumes it.
pub fn pause_syncing(connection: &Connection, account_id: &str, paused: bool) -> Result<()> {
    connection.execute(
        "UPDATE accounts SET sync_paused = ?2 WHERE id = ?1",
        rusqlite::params![account_id, paused],
    )?;
    Ok(())
}

pub fn record_sync_result(connection: &Connection, account_id: &str, problem: Option<&str>) -> Result<()> {
    match problem {
        None => connection.execute(
            "UPDATE accounts SET sync_problem = '', last_synced_at = unixepoch() WHERE id = ?1",
            params![account_id],
        )?,
        Some(problem) => connection.execute(
            "UPDATE accounts SET sync_problem = ?2 WHERE id = ?1",
            params![account_id, problem],
        )?,
    };
    Ok(())
}

/// Stops syncing the account and drops the changes it hasn't sent yet. Its
/// mail stays on this computer.
pub fn archive_account(connection: &Connection, account_id: &str) -> Result<()> {
    connection.execute(
        "UPDATE accounts SET archived_at = unixepoch() WHERE id = ?1",
        params![account_id],
    )?;
    connection.execute(
        "DELETE FROM pending_changes WHERE state = 'waiting'
           AND target IN (SELECT id FROM messages WHERE account_id = ?1)",
        params![account_id],
    )?;
    Ok(())
}
