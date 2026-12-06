//! The Settings page: notifications, and the MCP server that lets AI apps on
//! this computer use Scritto, each permission switched on by the person.

use anyhow::{Result, bail};
use base64::Engine;
use base64::engine::general_purpose::URL_SAFE_NO_PAD as BASE64_URL_SAFE_NO_PAD;
use rusqlite::{Connection, OptionalExtension, params};
use serde::Serialize;
use ts_rs::TS;

/// Switches as (setting name, name shown, what it allows).
pub const SWITCHES: [(&str, &str, &str); 9] = [
    (
        "notifications",
        "Notifications",
        "Reminders, to-dos and events that are due",
    ),
    (
        "hold_new_senders",
        "Hold mail from new senders for review",
        "Allow or block first-time senders before they reach the inbox",
    ),
    (
        "mcp",
        "MCP server",
        "AI apps on this computer can use Scritto, as far as allowed below",
    ),
    ("mcp_read_mail", "Read mail", "Search mail and read conversations"),
    (
        "mcp_write_drafts",
        "Write emails",
        "Start emails, which open here for you to check and send",
    ),
    ("mcp_todos", "To-dos", "List to-dos and add new ones"),
    ("mcp_calendar", "Calendar", "Read the calendar's events"),
    (
        "calendar_todos",
        "To-dos with a date",
        "Shown in the calendar on their day",
    ),
    ("calendar_reminders", "Reminders", "Shown in the calendar at their time"),
];

/// The looks the app comes in; the first is the one it starts with.
pub const THEMES: [&str; 6] = ["paper", "graphite", "adwaita", "sage", "midnight", "coral"];
/// Light or dark: "auto" follows the system.
pub const APPEARANCES: [&str; 3] = ["auto", "light", "dark"];

/// On until the person switches them off; every other switch starts off.
const ON_AT_FIRST: [&str; 4] = [
    "notifications",
    "hold_new_senders",
    "calendar_todos",
    "calendar_reminders",
];

#[derive(Debug, Clone, PartialEq, Serialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct SettingsScreen {
    pub switches: Vec<SettingSwitch>,
    /// Where AI apps reach the MCP server, and the key they sign in with; empty while it is off.
    pub mcp_address: String,
    pub mcp_key: String,
    /// Blocked addresses, and "@domain" for blocked domains.
    pub blocked_senders: Vec<String>,
    pub rule_count: u32,
    /// One of `THEMES`.
    pub theme: String,
    /// One of `APPEARANCES`.
    pub appearance: String,
}

#[derive(Debug, Clone, PartialEq, Serialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct SettingSwitch {
    pub setting: String,
    pub name: String,
    pub detail: String,
    pub is_on: bool,
}

pub fn read_settings_screen(connection: &Connection, mcp_address: &str) -> Result<SettingsScreen> {
    let mut switches = Vec::new();
    for (setting, name, detail) in SWITCHES {
        switches.push(SettingSwitch {
            setting: setting.to_owned(),
            name: name.to_owned(),
            detail: detail.to_owned(),
            is_on: is_on(connection, setting)?,
        });
    }
    let mcp_is_on = is_on(connection, "mcp")?;
    Ok(SettingsScreen {
        switches,
        mcp_address: if mcp_is_on {
            mcp_address.to_owned()
        } else {
            String::new()
        },
        mcp_key: if mcp_is_on {
            read_text(connection, "mcp_key")?.unwrap_or_default()
        } else {
            String::new()
        },
        blocked_senders: blocked_senders(connection)?,
        rule_count: connection.query_row("SELECT count(*) FROM rules", [], |row| row.get(0))?,
        theme: read_text(connection, "theme")?.unwrap_or_else(|| THEMES[0].to_owned()),
        appearance: read_text(connection, "appearance")?.unwrap_or_else(|| APPEARANCES[0].to_owned()),
    })
}

fn blocked_senders(connection: &Connection) -> Result<Vec<String>> {
    let mut statement = connection.prepare(
        "SELECT sender_or_domain FROM sender_decisions WHERE decision = 'blocked' ORDER BY sender_or_domain",
    )?;
    let senders = statement
        .query_map([], |row| row.get(0))?
        .collect::<rusqlite::Result<Vec<String>>>()?;
    Ok(senders)
}

pub fn is_on(connection: &Connection, setting: &str) -> Result<bool> {
    Ok(match read_text(connection, setting)? {
        Some(value) => value == "on",
        None => ON_AT_FIRST.contains(&setting),
    })
}

/// Switching the MCP server on gives it a new key, so an old one stops working.
pub fn switch(connection: &Connection, setting: &str, is_on: bool) -> Result<()> {
    if !SWITCHES.iter().any(|(name, ..)| *name == setting) {
        bail!("There is no setting called {setting}.");
    }
    save_text(connection, setting, if is_on { "on" } else { "off" })?;
    if setting == "mcp" && is_on {
        let mut random_bytes = [0u8; 24];
        getrandom::fill(&mut random_bytes)?;
        let key = BASE64_URL_SAFE_NO_PAD.encode(random_bytes);
        save_text(connection, "mcp_key", &key)?;
    }
    Ok(())
}

pub fn choose_look(connection: &Connection, theme: &str, appearance: &str) -> Result<()> {
    if !THEMES.contains(&theme) {
        bail!("There is no theme called {theme}.");
    }
    if !APPEARANCES.contains(&appearance) {
        bail!("There is no appearance called {appearance}.");
    }
    save_text(connection, "theme", theme)?;
    save_text(connection, "appearance", appearance)
}

pub fn read_text(connection: &Connection, name: &str) -> Result<Option<String>> {
    Ok(connection
        .query_row("SELECT value FROM settings WHERE name = ?1", params![name], |row| {
            row.get(0)
        })
        .optional()?)
}

pub fn save_text(connection: &Connection, name: &str, value: &str) -> Result<()> {
    connection.execute(
        "INSERT INTO settings (name, value) VALUES (?1, ?2) ON CONFLICT (name) DO UPDATE SET value = ?2",
        params![name, value],
    )?;
    Ok(())
}
