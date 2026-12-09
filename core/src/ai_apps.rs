//! Claude Code and Codex on this computer: what they may do with each
//! account's mail, which of them connected, and what they made, which the
//! person can review or undo for 30 days. They never send mail.

use std::ffi::OsString;
use std::path::{Path, PathBuf};
use std::process::{Command, Stdio};
use std::sync::OnceLock;

use anyhow::Result;
use jiff::ZonedDateTime;
use rusqlite::{Connection, OptionalExtension, params};
use serde::{Deserialize, Serialize};
use ts_rs::TS;
use ulid::Ulid;

use crate::calendar::day_start;
use crate::settings;
use crate::time_labels::{day_section_label, local_time, short_time_label};

const KEEP_ACTIVITY_FOR_SECONDS: i64 = 30 * 86_400;

#[derive(Debug, Clone, PartialEq, Serialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct ClaudeCodeAndCodexScreen {
    /// The MCP server is switched on.
    pub is_on: bool,
    /// "on since 09:12"; empty while off.
    pub on_since_label: String,
    pub apps: Vec<AiAppRow>,
    pub same_for_every_account: bool,
    pub can_read_todos_and_notes: bool,
    pub accounts: Vec<AccountPermissions>,
    /// "Today", "Yesterday", ... newest first.
    pub activity: Vec<ActivityGroup>,
}

#[derive(Debug, Clone, PartialEq, Serialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct AiAppRow {
    /// "Claude Code" or "Codex".
    pub name: String,
    /// "Last used 11:26 · 12 actions today", or "Not set up yet".
    pub detail: String,
    /// What to run in a terminal to set it up.
    pub setup_command: String,
}

#[derive(Debug, Clone, PartialEq, Serialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct AccountPermissions {
    pub account_id: String,
    pub email_address: String,
    pub color: String,
    pub is_archived: bool,
    pub can_read: bool,
    pub can_draft: bool,
    pub can_plan: bool,
}

#[derive(Debug, Clone, PartialEq, Serialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct ActivityGroup {
    pub title: String,
    pub rows: Vec<ActivityRow>,
}

#[derive(Debug, Clone, PartialEq, Serialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct ActivityRow {
    pub activity_id: String,
    pub summary: String,
    /// "Claude Code · 11:26 · Re: Q4 budget", or "... · undone by you".
    pub detail: String,
    /// "draft", "todo" or "note".
    pub made_kind: String,
    pub made_id: String,
    /// Set for a reply: Review opens the conversation.
    pub conversation_id: Option<String>,
    pub is_undone: bool,
    /// Still there to review and undo: a draft that was sent is not.
    pub still_exists: bool,
}

#[derive(Debug, Clone, Copy, PartialEq, Deserialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub enum AiPermission {
    Read,
    Draft,
    Plan,
}

impl AiPermission {
    /// What an account allows before the person chose: reading and drafting,
    /// so connecting Claude Code or Codex is enough for Draft reply.
    fn allowed_at_first(self) -> bool {
        !matches!(self, AiPermission::Plan)
    }

    fn column(self) -> &'static str {
        match self {
            AiPermission::Read => "can_read",
            AiPermission::Draft => "can_draft",
            AiPermission::Plan => "can_plan",
        }
    }
}

/// The name an app shows under: Claude Code and Codex by theirs, others as they call themselves.
pub fn app_label(client_name: &str) -> String {
    let lowercase = client_name.to_lowercase();
    if lowercase.contains("claude") {
        "Claude Code".to_owned()
    } else if lowercase.contains("codex") {
        "Codex".to_owned()
    } else if client_name.is_empty() {
        "An AI app".to_owned()
    } else {
        client_name.to_owned()
    }
}

/// Where the MCP server's port and key are kept for `scritto-mcp` to read.
pub fn mcp_key_file_location() -> Option<PathBuf> {
    let home = PathBuf::from(std::env::var_os("HOME")?);
    if cfg!(target_os = "macos") {
        return Some(home.join("Library/Application Support/Scritto/mcp.json"));
    }
    let config_folder = std::env::var_os("XDG_CONFIG_HOME")
        .map(PathBuf::from)
        .unwrap_or_else(|| home.join(".config"));
    Some(config_folder.join("scritto/mcp.json"))
}

fn setup_command(tool: &str) -> String {
    let bridge = crate::ai_app_setup::mcp_bridge_path();
    let bridge = if bridge.contains(' ') {
        format!("\"{bridge}\"")
    } else {
        bridge
    };
    format!("{tool} mcp add scritto -- {bridge}")
}

pub fn read_claude_code_and_codex_screen(
    connection: &Connection,
    on_since: Option<i64>,
    now: &ZonedDateTime,
) -> Result<ClaudeCodeAndCodexScreen> {
    let is_on = settings::is_on(connection, "mcp")?;
    let apps = [("Claude Code", "claude"), ("Codex", "codex")]
        .into_iter()
        .map(|(name, tool)| read_app_row(connection, name, tool, now))
        .collect::<Result<Vec<_>>>()?;
    Ok(ClaudeCodeAndCodexScreen {
        is_on,
        on_since_label: match on_since {
            Some(since) if is_on => format!("on since {}", short_time_label(since, now)),
            _ => String::new(),
        },
        apps,
        same_for_every_account: settings::is_on(connection, "ai_same_for_every_account")?,
        can_read_todos_and_notes: settings::is_on(connection, "ai_read_plans")?,
        accounts: read_account_permissions(connection)?,
        activity: read_activity(connection, now)?,
    })
}

fn read_app_row(connection: &Connection, name: &str, tool: &str, now: &ZonedDateTime) -> Result<AiAppRow> {
    let last_used_at: Option<i64> = connection.query_row(
        "SELECT max(last_used_at) FROM ai_apps WHERE lower(name) LIKE ?1",
        params![format!("%{tool}%")],
        |row| row.get(0),
    )?;
    let start_of_today = day_start(now.date(), now.time_zone());
    let actions_today: u32 = connection.query_row(
        "SELECT count(*) FROM ai_activity WHERE app_name = ?1 AND happened_at >= ?2",
        params![name, start_of_today],
        |row| row.get(0),
    )?;
    let detail = match last_used_at {
        None => "Not set up yet".to_owned(),
        Some(last_used_at) => {
            let actions = match actions_today {
                0 => String::new(),
                1 => " · 1 action today".to_owned(),
                count => format!(" · {count} actions today"),
            };
            format!("Last used {}{actions}", short_time_label(last_used_at, now))
        }
    };
    Ok(AiAppRow {
        name: name.to_owned(),
        detail,
        setup_command: setup_command(tool),
    })
}

fn read_account_permissions(connection: &Connection) -> Result<Vec<AccountPermissions>> {
    let mut statement = connection.prepare(
        "SELECT accounts.id, accounts.email_address, accounts.color, accounts.archived_at IS NOT NULL,
                coalesce(can_read, 1), coalesce(can_draft, 1), coalesce(can_plan, 0)
         FROM accounts LEFT JOIN ai_permissions ON ai_permissions.account_id = accounts.id
         ORDER BY accounts.created_at",
    )?;
    let accounts = statement
        .query_map([], |row| {
            Ok(AccountPermissions {
                account_id: row.get(0)?,
                email_address: row.get(1)?,
                color: row.get(2)?,
                is_archived: row.get(3)?,
                can_read: row.get(4)?,
                can_draft: row.get(5)?,
                can_plan: row.get(6)?,
            })
        })?
        .collect::<rusqlite::Result<Vec<_>>>()?;
    Ok(accounts)
}

/// With "Same for every account" on, the change is made on every account.
pub fn set_permission(
    connection: &Connection,
    account_id: &str,
    permission: AiPermission,
    is_allowed: bool,
) -> Result<()> {
    let column = permission.column();
    let account_ids: Vec<String> = if settings::is_on(connection, "ai_same_for_every_account")? {
        let mut statement = connection.prepare("SELECT id FROM accounts")?;
        statement
            .query_map([], |row| row.get(0))?
            .collect::<rusqlite::Result<Vec<_>>>()?
    } else {
        vec![account_id.to_owned()]
    };
    for account_id in account_ids {
        connection.execute(
            "INSERT OR IGNORE INTO ai_permissions (account_id, can_read, can_draft, can_plan) VALUES (?1, 1, 1, 0)",
            params![account_id],
        )?;
        connection.execute(
            &format!("UPDATE ai_permissions SET {column} = ?2 WHERE account_id = ?1"),
            params![account_id, is_allowed],
        )?;
    }
    Ok(())
}

/// Switching it on gives every account the first account's permissions.
pub fn set_same_for_every_account(connection: &Connection, is_on: bool) -> Result<()> {
    settings::save_text(
        connection,
        "ai_same_for_every_account",
        if is_on { "on" } else { "off" },
    )?;
    if is_on {
        connection.execute(
            "INSERT INTO ai_permissions (account_id, can_read, can_draft, can_plan)
             SELECT accounts.id, coalesce(first.can_read, 1), coalesce(first.can_draft, 1), coalesce(first.can_plan, 0)
             FROM accounts LEFT JOIN (
                 SELECT ai_permissions.* FROM accounts JOIN ai_permissions ON ai_permissions.account_id = accounts.id
                 ORDER BY accounts.created_at LIMIT 1
             ) AS first
             WHERE true
             ON CONFLICT (account_id) DO UPDATE SET
                 can_read = excluded.can_read, can_draft = excluded.can_draft, can_plan = excluded.can_plan",
            [],
        )?;
    }
    Ok(())
}

pub fn account_allows(connection: &Connection, account_id: &str, permission: AiPermission) -> Result<bool> {
    let allowed = connection
        .query_row(
            &format!(
                "SELECT {} FROM ai_permissions WHERE account_id = ?1",
                permission.column()
            ),
            params![account_id],
            |row| row.get(0),
        )
        .optional()?;
    Ok(allowed.unwrap_or(permission.allowed_at_first()))
}

/// The accounts that allow it, oldest first.
pub fn accounts_that_allow(connection: &Connection, permission: AiPermission) -> Result<Vec<String>> {
    let mut statement = connection.prepare(&format!(
        "SELECT accounts.id FROM accounts LEFT JOIN ai_permissions ON ai_permissions.account_id = accounts.id
         WHERE coalesce(ai_permissions.{}, {}) ORDER BY accounts.created_at",
        permission.column(),
        permission.allowed_at_first() as u8
    ))?;
    let account_ids = statement
        .query_map([], |row| row.get(0))?
        .collect::<rusqlite::Result<Vec<_>>>()?;
    Ok(account_ids)
}

pub fn record_app_used(connection: &Connection, client_name: &str, now: &ZonedDateTime) -> Result<()> {
    connection.execute(
        "INSERT INTO ai_apps (name, last_used_at) VALUES (?1, ?2)
         ON CONFLICT (name) DO UPDATE SET last_used_at = ?2",
        params![client_name, now.timestamp().as_second()],
    )?;
    Ok(())
}

/// The app to ask for a reply draft: the one used last.
pub fn app_used_last(connection: &Connection) -> Result<Option<String>> {
    let client_name: Option<String> = connection
        .query_row(
            "SELECT name FROM ai_apps ORDER BY last_used_at DESC LIMIT 1",
            [],
            |row| row.get(0),
        )
        .optional()?;
    Ok(client_name.map(|name| app_label(&name)))
}

/// Runs Claude Code or Codex once, without a window, to draft the reply through Scritto's tools.
/// It looks for the app with the person's shell PATH, so call it off the main thread.
pub fn reply_draft_command(app_name: &str, conversation_id: &str) -> Option<Command> {
    let prompt = format!(
        "The person asked for a draft of their reply to an email in Scritto. \
         Use the scritto tools: read conversation {conversation_id} with read_conversation, \
         then draft the reply with write_reply. Write it as the person, short, in the language \
         and tone of the conversation, and say what was done if the to-dos or notes show it. \
         Do nothing else."
    );
    let path = shell_path();
    let mut command = match app_name {
        "Claude Code" => {
            let mut command = Command::new(find_program("claude", path)?);
            command.args([
                "-p",
                &prompt,
                "--allowedTools",
                "mcp__scritto__read_conversation,mcp__scritto__read_note,mcp__scritto__write_reply",
            ]);
            command
        }
        "Codex" => {
            let mut command = Command::new(find_program("codex", path)?);
            command.args(["exec", "--ephemeral", "--skip-git-repo-check"]);
            // Without a person to ask, Codex would cancel the calls to Scritto's tools.
            for tool in ["read_conversation", "read_note", "write_reply"] {
                command.args(["-c", &format!("mcp_servers.scritto.tools.{tool}.approval_mode=\"approve\"")]);
            }
            command.arg(&prompt);
            command
        }
        _ => return None,
    };
    command
        .env("PATH", path)
        .current_dir(std::env::temp_dir())
        .stdin(Stdio::null())
        .stdout(Stdio::null())
        .stderr(Stdio::null());
    Some(command)
}

/// An app opened from the Dock or Finder gets a short PATH without the folders
/// `claude` and `codex` are installed in (~/.local/bin, /opt/homebrew/bin...),
/// so they are looked for with the PATH the person's own shell sets up, then
/// in the usual folders.
pub(crate) fn shell_path() -> &'static OsString {
    static PATH: OnceLock<OsString> = OnceLock::new();
    PATH.get_or_init(|| {
        let home = std::env::var_os("HOME").map(PathBuf::from).unwrap_or_default();
        let usual_folders = [
            home.join(".local/bin"),
            home.join(".claude/local"),
            home.join(".npm-global/bin"),
            home.join(".bun/bin"),
            PathBuf::from("/opt/homebrew/bin"),
            PathBuf::from("/usr/local/bin"),
        ];
        let shell_folders = login_shell_path()
            .into_iter()
            .chain(std::env::var_os("PATH"))
            .flat_map(|path| std::env::split_paths(&path).collect::<Vec<_>>());
        let mut folders: Vec<PathBuf> = Vec::new();
        for folder in shell_folders.chain(usual_folders) {
            if !folder.as_os_str().is_empty() && !folders.contains(&folder) {
                folders.push(folder);
            }
        }
        std::env::join_paths(folders).unwrap_or_default()
    })
}

/// The PATH an interactive login shell has, where people set it up.
fn login_shell_path() -> Option<OsString> {
    const MARK: &str = "__scritto_path__";
    let shell = std::env::var_os("SHELL").unwrap_or_else(|| "/bin/zsh".into());
    let output = Command::new(shell)
        .args(["-ilc", &format!("printf '\\n{MARK}%s\\n' \"$PATH\"")])
        .stdin(Stdio::null())
        .stderr(Stdio::null())
        .output()
        .ok()?;
    let output = String::from_utf8_lossy(&output.stdout);
    let path = output.lines().find_map(|line| line.strip_prefix(MARK))?;
    (!path.is_empty()).then(|| path.into())
}

pub(crate) fn find_program(name: &str, path: &OsString) -> Option<PathBuf> {
    std::env::split_paths(path)
        .map(|folder| folder.join(name))
        .find(|program| is_executable(program))
}

fn is_executable(program: &Path) -> bool {
    #[cfg(unix)]
    {
        use std::os::unix::fs::PermissionsExt;
        program.metadata().is_ok_and(|metadata| metadata.is_file() && metadata.permissions().mode() & 0o111 != 0)
    }
    #[cfg(not(unix))]
    program.is_file()
}

pub struct MadeByAnApp<'a> {
    pub app_name: &'a str,
    pub summary: String,
    pub about: String,
    pub made_kind: &'a str,
    pub made_id: &'a str,
    pub conversation_id: Option<&'a str>,
}

/// Also forgets what is older than 30 days.
pub fn log_activity(connection: &Connection, made: &MadeByAnApp, now: &ZonedDateTime) -> Result<()> {
    let now = now.timestamp().as_second();
    connection.execute(
        "DELETE FROM ai_activity WHERE happened_at < ?1",
        params![now - KEEP_ACTIVITY_FOR_SECONDS],
    )?;
    connection.execute(
        "INSERT INTO ai_activity (id, app_name, happened_at, summary, about, made_kind, made_id, conversation_id)
         VALUES (?1, ?2, ?3, ?4, ?5, ?6, ?7, ?8)",
        params![
            Ulid::generate().to_string(),
            made.app_name,
            now,
            made.summary,
            made.about,
            made.made_kind,
            made.made_id,
            made.conversation_id,
        ],
    )?;
    Ok(())
}

fn read_activity(connection: &Connection, now: &ZonedDateTime) -> Result<Vec<ActivityGroup>> {
    let mut statement = connection.prepare(
        "SELECT id, app_name, happened_at, summary, about, made_kind, made_id, conversation_id,
                undone_at IS NOT NULL,
                CASE made_kind
                    WHEN 'draft' THEN EXISTS (SELECT 1 FROM drafts WHERE drafts.id = made_id AND send_at IS NULL)
                    WHEN 'todo' THEN EXISTS (SELECT 1 FROM todos WHERE todos.id = made_id AND deleted_at IS NULL)
                    ELSE EXISTS (SELECT 1 FROM notes WHERE notes.id = made_id AND deleted_at IS NULL)
                END
         FROM ai_activity WHERE happened_at >= ?1 ORDER BY happened_at DESC",
    )?;
    let since = now.timestamp().as_second() - KEEP_ACTIVITY_FOR_SECONDS;
    let rows = statement
        .query_map(params![since], |row| {
            let happened_at: i64 = row.get(2)?;
            let is_undone: bool = row.get(8)?;
            let about: String = row.get(4)?;
            let time = local_time(happened_at, now).strftime("%H:%M").to_string();
            let mut detail = format!("{} · {time}", row.get::<_, String>(1)?);
            if is_undone {
                detail.push_str(" · undone by you");
            } else if !about.is_empty() {
                detail.push_str(&format!(" · {about}"));
            }
            Ok((
                day_section_label(happened_at, now),
                ActivityRow {
                    activity_id: row.get(0)?,
                    summary: row.get(3)?,
                    detail,
                    made_kind: row.get(5)?,
                    made_id: row.get(6)?,
                    conversation_id: row.get(7)?,
                    is_undone,
                    still_exists: row.get(9)?,
                },
            ))
        })?
        .collect::<rusqlite::Result<Vec<_>>>()?;
    let mut groups: Vec<ActivityGroup> = Vec::new();
    for (title, row) in rows {
        match groups.last_mut() {
            Some(group) if group.title == title => group.rows.push(row),
            _ => groups.push(ActivityGroup { title, rows: vec![row] }),
        }
    }
    Ok(groups)
}

/// What the activity made, so it can be deleted, and marks it undone.
pub fn mark_activity_undone(
    connection: &Connection,
    activity_id: &str,
    now: &ZonedDateTime,
) -> Result<(String, String)> {
    let made = connection.query_row(
        "SELECT made_kind, made_id FROM ai_activity WHERE id = ?1",
        params![activity_id],
        |row| Ok((row.get(0)?, row.get(1)?)),
    )?;
    connection.execute(
        "UPDATE ai_activity SET undone_at = ?2 WHERE id = ?1",
        params![activity_id, now.timestamp().as_second()],
    )?;
    Ok(made)
}

/// Disconnect: the server stops and both apps are forgotten; what they made stays.
pub fn forget_apps(connection: &Connection) -> Result<()> {
    settings::save_text(connection, "mcp", "off")?;
    connection.execute("DELETE FROM settings WHERE name = 'mcp_key'", [])?;
    connection.execute("DELETE FROM ai_apps", [])?;
    Ok(())
}
