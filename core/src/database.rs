use std::path::Path;

use anyhow::{Context, Result};
use rusqlite::Connection;

const MIGRATIONS: &[&str] = &[
    include_str!("../migrations/0001_create_tables.sql"),
    include_str!("../migrations/0002_writing.sql"),
    include_str!("../migrations/0003_planning.sql"),
    include_str!("../migrations/0004_bundles.sql"),
    include_str!("../migrations/0005_rules.sql"),
    include_str!("../migrations/0006_archived_accounts.sql"),
    include_str!("../migrations/0007_jmap.sql"),
    include_str!("../migrations/0008_settings.sql"),
    include_str!("../migrations/0009_notes_and_connections.sql"),
    include_str!("../migrations/0010_reminders_are_todos.sql"),
    include_str!("../migrations/0011_invitations.sql"),
    include_str!("../migrations/0012_claude_code_and_codex.sql"),
    include_str!("../migrations/0013_bundle_model.sql"),
    include_str!("../migrations/0014_merge_conversations.sql"),
    include_str!("../migrations/0015_pause_syncing.sql"),
    include_str!("../migrations/0016_html_drafts.sql"),
    include_str!("../migrations/0017_reply_below.sql"),
    include_str!("../migrations/0018_meeting_notes.sql"),
    include_str!("../migrations/0019_verified_senders.sql"),
];

/// The migration that made conversations merge: mail saved before it may sit in
/// several conversations that belong together.
const CONVERSATIONS_MERGE_FROM: usize = 14;

pub fn open_database(database_file: &Path) -> Result<Connection> {
    let connection = Connection::open(database_file).with_context(|| format!("opening {}", database_file.display()))?;
    connection.pragma_update(None, "journal_mode", "WAL")?;
    connection.pragma_update(None, "foreign_keys", "ON")?;
    connection.pragma_update(None, "synchronous", "NORMAL")?;
    connection.busy_timeout(std::time::Duration::from_secs(5))?;
    Ok(connection)
}

pub fn bring_schema_up_to_date(connection: &mut Connection) -> Result<()> {
    let applied: i64 = connection.pragma_query_value(None, "user_version", |row| row.get(0))?;
    let transaction = connection.transaction()?;
    for (index, migration) in MIGRATIONS.iter().enumerate().skip(applied as usize) {
        transaction
            .execute_batch(migration)
            .with_context(|| format!("applying migration {}", index + 1))?;
    }
    if applied > 0 && (applied as usize) < CONVERSATIONS_MERGE_FROM {
        crate::mail_store::join_split_conversations(&transaction).context("joining split conversations")?;
    }
    transaction.pragma_update(None, "user_version", MIGRATIONS.len() as i64)?;
    transaction.commit()?;
    Ok(())
}
