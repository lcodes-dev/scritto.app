use anyhow::Result;
use jiff::ZonedDateTime;
use rusqlite::{Connection, params};
use serde::Serialize;
use ts_rs::TS;

use crate::accounts::NOT_IN_AN_ARCHIVED_ACCOUNT;
use crate::bundles::BUNDLE_OF_NEWEST;
use crate::senders::NOT_FROM_A_BLOCKED_SENDER;
use crate::time_labels::short_time_label;
use crate::today::read_today_screen;

#[derive(Debug, Clone, PartialEq, Serialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct SidebarScreen {
    pub things_needing_you: u32,
    pub unread_conversations_in_inbox: u32,
    pub conversations_in_later: u32,
    pub accounts: Vec<SidebarAccount>,
}

#[derive(Debug, Clone, PartialEq, Serialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct SidebarAccount {
    pub account_id: String,
    pub name: String,
    pub email_address: String,
    pub color: String,
    /// "Up to date, 09:41", or what went wrong the last time.
    pub sync_status: String,
    pub has_sync_problem: bool,
    /// Scritto is talking to its server right now: getting or sending changes.
    pub is_syncing: bool,
    /// The person paused syncing it.
    pub is_paused: bool,
    pub is_archived: bool,
    /// "browser", "password", or "" when it doesn't sign in (demo mail).
    pub sign_in: String,
    pub unread_conversations_in_inbox: u32,
}

pub fn read_sidebar_screen(connection: &Connection, now: &ZonedDateTime) -> Result<SidebarScreen> {
    let today = read_today_screen(connection, now)?;
    let things_needing_you = today.things_needing_you() as u32;
    let now_in_seconds = now.timestamp().as_second();
    let unread_in_inbox_of_account = |account_id: Option<&str>| -> rusqlite::Result<u32> {
        connection.query_row(
            &format!(
                "SELECT count(*) FROM conversations JOIN messages AS newest ON newest.id = conversations.newest_message_id
                 WHERE conversations.is_in_inbox = 1 AND conversations.shown_at <= ?1 AND conversations.unread_count > 0
                   AND {NOT_FROM_A_BLOCKED_SENDER} AND {BUNDLE_OF_NEWEST} IS NULL
                   AND {NOT_IN_AN_ARCHIVED_ACCOUNT} AND (?2 IS NULL OR conversations.account_id = ?2)"
            ),
            params![now_in_seconds, account_id],
            |row| row.get(0),
        )
    };
    let unread_conversations_in_inbox = unread_in_inbox_of_account(None)?;
    let conversations_in_later = connection.query_row(
        "SELECT count(*) FROM conversations WHERE is_in_inbox = 1 AND later_until > ?1",
        params![now_in_seconds],
        |row| row.get(0),
    )?;

    let mut statement = connection.prepare(
        "SELECT id, display_name, email_address, color, sync_problem, last_synced_at, provider, archived_at IS NOT NULL,
                sync_paused
         FROM accounts ORDER BY archived_at IS NOT NULL, created_at, display_name",
    )?;
    let mut accounts = statement
        .query_map([], |row| {
            let sync_problem: String = row.get(4)?;
            let last_synced_at: Option<i64> = row.get(5)?;
            let provider: String = row.get(6)?;
            let is_archived: bool = row.get(7)?;
            let is_paused: bool = row.get(8)?;
            let sync_status = match (sync_problem.is_empty(), last_synced_at) {
                _ if is_archived => "Archived, kept on this computer".to_owned(),
                _ if is_paused => "Syncing paused".to_owned(),
                (false, _) => sync_problem.clone(),
                _ if provider == "demo" => "Demo mail, not synced".to_owned(),
                (true, Some(last_synced_at)) => format!("Up to date, {}", short_time_label(last_synced_at, now)),
                (true, None) => "Getting your mail…".to_owned(),
            };
            Ok(SidebarAccount {
                account_id: row.get(0)?,
                name: row.get(1)?,
                email_address: row.get(2)?,
                color: row.get(3)?,
                sync_status,
                has_sync_problem: !sync_problem.is_empty() && !is_archived && !is_paused,
                is_syncing: false,
                is_paused,
                is_archived,
                sign_in: crate::accounts::sign_in_kind(&provider).to_owned(),
                unread_conversations_in_inbox: 0,
            })
        })?
        .collect::<rusqlite::Result<Vec<_>>>()?;
    for account in &mut accounts {
        account.unread_conversations_in_inbox = unread_in_inbox_of_account(Some(&account.account_id))?;
    }

    Ok(SidebarScreen {
        things_needing_you,
        unread_conversations_in_inbox,
        conversations_in_later,
        accounts,
    })
}
