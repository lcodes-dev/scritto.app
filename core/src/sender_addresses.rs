//! The addresses mail is sent from. Each account has its own address, and the
//! person can add more (aliases the provider lets them send from), each with a
//! name and a signature.

use anyhow::{Result, bail};
use rusqlite::{Connection, params};
use serde::{Deserialize, Serialize};
use ts_rs::TS;
use ulid::Ulid;

#[derive(Debug, Clone, PartialEq, Serialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct SenderAddressesScreen {
    pub accounts: Vec<AccountSenderAddresses>,
}

#[derive(Debug, Clone, PartialEq, Serialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct AccountSenderAddresses {
    pub account_id: String,
    pub account_name: String,
    pub account_color: String,
    /// The account's own address first.
    pub sender_addresses: Vec<SenderAddress>,
}

#[derive(Debug, Clone, PartialEq, Serialize, Deserialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct SenderAddress {
    pub id: String,
    pub email_address: String,
    pub display_name: String,
    pub signature: String,
}

pub fn read_sender_addresses_screen(connection: &Connection) -> Result<SenderAddressesScreen> {
    let mut statement = connection.prepare("SELECT id, display_name, color FROM accounts ORDER BY created_at")?;
    let accounts = statement
        .query_map([], |row| Ok((row.get(0)?, row.get(1)?, row.get(2)?)))?
        .collect::<rusqlite::Result<Vec<(String, String, String)>>>()?;
    let accounts = accounts
        .into_iter()
        .map(|(account_id, account_name, account_color)| {
            Ok(AccountSenderAddresses {
                sender_addresses: read_sender_addresses_of_account(connection, &account_id)?,
                account_id,
                account_name,
                account_color,
            })
        })
        .collect::<Result<Vec<_>>>()?;
    Ok(SenderAddressesScreen { accounts })
}

pub fn read_sender_addresses_of_account(connection: &Connection, account_id: &str) -> Result<Vec<SenderAddress>> {
    let mut statement = connection.prepare(
        "SELECT id, email_address, display_name, signature FROM sender_addresses
         WHERE account_id = ?1 ORDER BY id != account_id, email_address",
    )?;
    let sender_addresses = statement
        .query_map(params![account_id], read_sender_address_row)?
        .collect::<rusqlite::Result<Vec<_>>>()?;
    Ok(sender_addresses)
}

pub fn read_sender_address(connection: &Connection, sender_address_id: &str) -> Result<SenderAddress> {
    Ok(connection.query_row(
        "SELECT id, email_address, display_name, signature FROM sender_addresses WHERE id = ?1",
        params![sender_address_id],
        read_sender_address_row,
    )?)
}

fn read_sender_address_row(row: &rusqlite::Row) -> rusqlite::Result<SenderAddress> {
    Ok(SenderAddress {
        id: row.get(0)?,
        email_address: row.get(1)?,
        display_name: row.get(2)?,
        signature: row.get(3)?,
    })
}

pub fn add_sender_address(connection: &Connection, account_id: &str, email_address: &str) -> Result<String> {
    let email_address = email_address.trim();
    if !email_address.contains('@') {
        bail!("Please type the whole email address.");
    }
    let id = Ulid::generate().to_string();
    connection.execute(
        "INSERT INTO sender_addresses (id, account_id, email_address, display_name) VALUES (?1, ?2, ?3, '')",
        params![id, account_id, email_address],
    )?;
    Ok(id)
}

/// Saves the name and signature; the address itself doesn't change.
pub fn save_sender_address(connection: &Connection, sender_address: &SenderAddress) -> Result<()> {
    connection.execute(
        "UPDATE sender_addresses SET display_name = ?2, signature = ?3 WHERE id = ?1",
        params![
            sender_address.id,
            sender_address.display_name.trim(),
            sender_address.signature.trim_end()
        ],
    )?;
    Ok(())
}

/// The account's own address can't be removed.
pub fn remove_sender_address(connection: &Connection, sender_address_id: &str) -> Result<()> {
    connection.execute(
        "DELETE FROM sender_addresses WHERE id = ?1 AND id != account_id",
        params![sender_address_id],
    )?;
    Ok(())
}
