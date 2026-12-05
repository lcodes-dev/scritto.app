use anyhow::{Result, bail};
use rusqlite::{Connection, params};
use serde::Deserialize;
use ts_rs::TS;
use ulid::Ulid;

use crate::browser_sign_in::BrowserSignInProvider;

const ACCOUNT_COLORS: [&str; 6] = ["#2F6BFF", "#E5484D", "#30A46C", "#F76B15", "#8E4EC6", "#12A594"];

/// What the person types to add an iCloud, Fastmail or other IMAP account.
#[derive(Debug, Clone, PartialEq, Deserialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct NewPasswordAccount {
    /// "icloud", "fastmail" or "imap".
    pub provider: String,
    pub email_address: String,
    pub password: String,
    /// Only for "imap".
    pub imap_host: String,
    pub imap_port: u16,
}

/// Where an account's mail is and how to sign in to it.
#[derive(Debug, Clone, PartialEq)]
pub struct MailServer {
    pub provider: String,
    pub email_address: String,
    pub imap_host: String,
    pub imap_port: u16,
    pub sign_in_name: String,
}

impl MailServer {
    pub fn for_new_account(new_account: &NewPasswordAccount) -> Result<MailServer> {
        let email_address = new_account.email_address.trim().to_owned();
        if !email_address.contains('@') {
            bail!("Please type the whole email address.");
        }
        let (imap_host, imap_port) = match new_account.provider.as_str() {
            "icloud" => ("imap.mail.me.com".to_owned(), 993),
            "fastmail" => ("imap.fastmail.com".to_owned(), 993),
            "imap" if new_account.imap_host.trim().is_empty() => bail!("Please type the IMAP server."),
            "imap" => (new_account.imap_host.trim().to_owned(), new_account.imap_port),
            other => bail!("unknown provider {other:?}"),
        };
        Ok(MailServer {
            provider: new_account.provider.clone(),
            sign_in_name: email_address.clone(),
            email_address,
            imap_host,
            imap_port,
        })
    }

    pub fn signed_in_in_browser(provider: &BrowserSignInProvider, email_address: &str) -> MailServer {
        MailServer {
            provider: provider.provider.to_owned(),
            email_address: email_address.to_owned(),
            imap_host: provider.imap_host.to_owned(),
            imap_port: 993,
            sign_in_name: email_address.to_owned(),
        }
    }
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
        "INSERT INTO accounts (id, email_address, display_name, provider, imap_host, imap_port, sign_in_name,
                               color, created_at)
         VALUES (?1, ?2, ?2, ?3, ?4, ?5, ?6, ?7, unixepoch())",
        params![
            account_id,
            server.email_address,
            server.provider,
            server.imap_host,
            server.imap_port,
            server.sign_in_name,
            ACCOUNT_COLORS[account_count as usize % ACCOUNT_COLORS.len()]
        ],
    )?;
    Ok(account_id)
}

pub fn read_mail_server(connection: &Connection, account_id: &str) -> Result<MailServer> {
    Ok(connection.query_row(
        "SELECT provider, email_address, imap_host, imap_port, sign_in_name FROM accounts WHERE id = ?1",
        params![account_id],
        |row| {
            Ok(MailServer {
                provider: row.get(0)?,
                email_address: row.get(1)?,
                imap_host: row.get(2)?,
                imap_port: row.get(3)?,
                sign_in_name: row.get(4)?,
            })
        },
    )?)
}

pub fn accounts_to_sync(connection: &Connection) -> Result<Vec<String>> {
    let mut statement = connection.prepare("SELECT id FROM accounts WHERE provider != 'demo' ORDER BY created_at")?;
    let account_ids = statement
        .query_map([], |row| row.get(0))?
        .collect::<rusqlite::Result<Vec<String>>>()?;
    Ok(account_ids)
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
