use anyhow::Result;
use jiff::ZonedDateTime;
use rusqlite::Connection;
use serde::Serialize;
use ts_rs::TS;

use crate::today::read_today_screen;

#[derive(Debug, Clone, PartialEq, Serialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct SidebarScreen {
    pub things_needing_you: u32,
    pub unread_in_inbox: u32,
}

pub fn read_sidebar_screen(connection: &Connection, now: &ZonedDateTime) -> Result<SidebarScreen> {
    let today = read_today_screen(connection, now)?;
    let things_needing_you = today.needs_you.iter().map(|section| section.rows.len() as u32).sum();
    let unread_in_inbox = connection.query_row(
        "SELECT count(*) FROM messages WHERE mailbox = 'inbox' AND NOT is_read",
        [],
        |row| row.get(0),
    )?;
    Ok(SidebarScreen {
        things_needing_you,
        unread_in_inbox,
    })
}
