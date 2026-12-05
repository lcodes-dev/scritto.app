//! Every change the user makes is applied to the local database at once and
//! saved as a pending change, which the sync loop later sends to the
//! provider. The same rows give undo: an undo restores the values from before
//! and either drops the pending change (not sent yet) or queues the opposite
//! one (already sent).

use anyhow::{Result, bail};
use rusqlite::{Connection, OptionalExtension, Transaction, params};
use serde::{Deserialize, Serialize};
use ts_rs::TS;
use ulid::Ulid;

#[derive(Debug, Clone, PartialEq, Deserialize, TS)]
#[serde(tag = "type", rename_all = "camelCase", rename_all_fields = "camelCase")]
#[ts(export)]
pub enum UserAction {
    OpenConversation { conversation_id: String },
    MarkConversationAsRead { conversation_id: String },
    MarkConversationAsUnread { conversation_id: String },
    ArchiveConversation { conversation_id: String },
    MoveConversationToInbox { conversation_id: String },
    MoveConversationToTrash { conversation_id: String },
    AlwaysLoadImagesFromSender { sender_address: String },
    RemoveAccount { account_id: String },
    UndoLastAction,
}

#[derive(Debug, Clone, Default, PartialEq, Serialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct ActionResult {
    /// A short confirmation to show, such as "Archived".
    pub confirmation: Option<String>,
    pub can_be_undone: bool,
}

#[derive(Debug, Clone, Copy, PartialEq)]
pub enum ChangeKind {
    SetRead,
    MoveToMailbox,
}

impl ChangeKind {
    pub fn as_str(self) -> &'static str {
        match self {
            ChangeKind::SetRead => "set_read",
            ChangeKind::MoveToMailbox => "move_to_mailbox",
        }
    }

    pub fn from_str(text: &str) -> Result<Self> {
        match text {
            "set_read" => Ok(ChangeKind::SetRead),
            "move_to_mailbox" => Ok(ChangeKind::MoveToMailbox),
            other => bail!("unknown change kind {other:?}"),
        }
    }
}

struct UserActionRecord {
    id: String,
    label: &'static str,
    can_be_undone: bool,
}

impl UserActionRecord {
    fn new(label: &'static str, can_be_undone: bool) -> Self {
        UserActionRecord {
            id: Ulid::generate().to_string(),
            label,
            can_be_undone,
        }
    }
}

pub fn perform_user_action(connection: &mut Connection, action: UserAction) -> Result<ActionResult> {
    let transaction = connection.transaction()?;
    let result = match action {
        UserAction::OpenConversation { conversation_id } => {
            let quiet_action = UserActionRecord::new("Opened", false);
            for message_id in messages_of_conversation(&transaction, &conversation_id, "NOT is_read")? {
                change_message(&transaction, &quiet_action, &message_id, ChangeKind::SetRead, "true")?;
            }
            ActionResult::default()
        }
        UserAction::MarkConversationAsRead { conversation_id } => {
            let message_ids = messages_of_conversation(&transaction, &conversation_id, "NOT is_read")?;
            change_with_undo(
                &transaction,
                "Marked as read",
                &message_ids,
                ChangeKind::SetRead,
                "true",
            )?
        }
        UserAction::MarkConversationAsUnread { conversation_id } => {
            let mut message_ids = messages_of_conversation(&transaction, &conversation_id, "mailbox != 'sent'")?;
            message_ids.truncate(1);
            change_with_undo(
                &transaction,
                "Marked as unread",
                &message_ids,
                ChangeKind::SetRead,
                "false",
            )?
        }
        UserAction::ArchiveConversation { conversation_id } => {
            let message_ids = messages_of_conversation(&transaction, &conversation_id, "mailbox = 'inbox'")?;
            change_with_undo(
                &transaction,
                "Archived",
                &message_ids,
                ChangeKind::MoveToMailbox,
                "archive",
            )?
        }
        UserAction::MoveConversationToInbox { conversation_id } => {
            let message_ids = messages_of_conversation(
                &transaction,
                &conversation_id,
                "mailbox IN ('archive', 'trash', 'spam')",
            )?;
            change_with_undo(
                &transaction,
                "Moved to Inbox",
                &message_ids,
                ChangeKind::MoveToMailbox,
                "inbox",
            )?
        }
        UserAction::MoveConversationToTrash { conversation_id } => {
            let message_ids = messages_of_conversation(&transaction, &conversation_id, "mailbox != 'trash'")?;
            change_with_undo(
                &transaction,
                "Moved to Trash",
                &message_ids,
                ChangeKind::MoveToMailbox,
                "trash",
            )?
        }
        UserAction::AlwaysLoadImagesFromSender { sender_address } => {
            transaction.execute(
                "INSERT OR IGNORE INTO senders_with_images_allowed (sender_address) VALUES (?1)",
                params![sender_address.to_lowercase()],
            )?;
            ActionResult::default()
        }
        UserAction::RemoveAccount { account_id } => {
            transaction.execute("DELETE FROM accounts WHERE id = ?1", params![account_id])?;
            ActionResult {
                confirmation: Some("Account removed".to_owned()),
                can_be_undone: false,
            }
        }
        UserAction::UndoLastAction => undo_last_action(&transaction)?,
    };
    transaction.commit()?;
    Ok(result)
}

/// The conversation's messages that match `condition`, newest first.
fn messages_of_conversation(transaction: &Transaction, conversation_id: &str, condition: &str) -> Result<Vec<String>> {
    let mut statement = transaction.prepare(&format!(
        "SELECT id FROM messages WHERE conversation_id = ?1 AND {condition} ORDER BY received_at DESC"
    ))?;
    let message_ids = statement
        .query_map(params![conversation_id], |row| row.get(0))?
        .collect::<rusqlite::Result<Vec<String>>>()?;
    Ok(message_ids)
}

fn change_with_undo(
    transaction: &Transaction,
    label: &'static str,
    message_ids: &[String],
    kind: ChangeKind,
    value_after: &str,
) -> Result<ActionResult> {
    let user_action = UserActionRecord::new(label, true);
    for message_id in message_ids {
        change_message(transaction, &user_action, message_id, kind, value_after)?;
    }
    Ok(ActionResult {
        confirmation: Some(label.to_owned()),
        can_be_undone: true,
    })
}

fn change_message(
    transaction: &Transaction,
    user_action: &UserActionRecord,
    message_id: &str,
    kind: ChangeKind,
    value_after: &str,
) -> Result<()> {
    let value_before = current_value(transaction, message_id, kind)?;
    if value_before == value_after {
        return Ok(());
    }
    apply_change_locally(transaction, message_id, kind, value_after)?;
    transaction.execute(
        "INSERT INTO pending_changes (id, user_action_id, user_action_label, can_be_undone, message_id,
                                      change_kind, value_before, value_after, created_at)
         VALUES (?1, ?2, ?3, ?4, ?5, ?6, ?7, ?8, unixepoch())",
        params![
            Ulid::generate().to_string(),
            user_action.id,
            user_action.label,
            user_action.can_be_undone,
            message_id,
            kind.as_str(),
            value_before,
            value_after
        ],
    )?;
    Ok(())
}

fn current_value(transaction: &Transaction, message_id: &str, kind: ChangeKind) -> Result<String> {
    let column = match kind {
        ChangeKind::SetRead => "CASE WHEN is_read THEN 'true' ELSE 'false' END",
        ChangeKind::MoveToMailbox => "mailbox",
    };
    let value = transaction
        .query_row(
            &format!("SELECT {column} FROM messages WHERE id = ?1"),
            params![message_id],
            |row| row.get(0),
        )
        .optional()?;
    match value {
        Some(value) => Ok(value),
        None => bail!("This email no longer exists."),
    }
}

fn apply_change_locally(transaction: &Transaction, message_id: &str, kind: ChangeKind, value: &str) -> Result<()> {
    match kind {
        ChangeKind::SetRead => transaction.execute(
            "UPDATE messages SET is_read = ?2 WHERE id = ?1",
            params![message_id, value == "true"],
        )?,
        ChangeKind::MoveToMailbox => transaction.execute(
            "UPDATE messages SET mailbox = ?2 WHERE id = ?1",
            params![message_id, value],
        )?,
    };
    Ok(())
}

struct ChangeToUndo {
    change_id: String,
    message_id: String,
    kind: String,
    value_before: String,
    state: String,
}

fn undo_last_action(transaction: &Transaction) -> Result<ActionResult> {
    let last_action: Option<(String, String)> = transaction
        .query_row(
            "SELECT user_action_id, user_action_label FROM pending_changes
             WHERE can_be_undone ORDER BY id DESC LIMIT 1",
            [],
            |row| Ok((row.get(0)?, row.get(1)?)),
        )
        .optional()?;
    let Some((user_action_id, label)) = last_action else {
        return Ok(ActionResult {
            confirmation: Some("Nothing to undo".to_owned()),
            can_be_undone: false,
        });
    };

    let mut statement = transaction.prepare(
        "SELECT id, message_id, change_kind, value_before, state FROM pending_changes
         WHERE user_action_id = ?1 ORDER BY id DESC",
    )?;
    let changes = statement
        .query_map(params![user_action_id], |row| {
            Ok(ChangeToUndo {
                change_id: row.get(0)?,
                message_id: row.get(1)?,
                kind: row.get(2)?,
                value_before: row.get(3)?,
                state: row.get(4)?,
            })
        })?
        .collect::<rusqlite::Result<Vec<_>>>()?;

    let undo = UserActionRecord::new("Undo", false);
    for change in changes {
        let kind = ChangeKind::from_str(&change.kind)?;
        if change.state == "waiting" {
            apply_change_locally(transaction, &change.message_id, kind, &change.value_before)?;
            transaction.execute("DELETE FROM pending_changes WHERE id = ?1", params![change.change_id])?;
        } else {
            transaction.execute(
                "UPDATE pending_changes SET can_be_undone = 0 WHERE id = ?1",
                params![change.change_id],
            )?;
            change_message(transaction, &undo, &change.message_id, kind, &change.value_before)?;
        }
    }
    Ok(ActionResult {
        confirmation: Some(format!("Undone: {}", label.to_lowercase())),
        can_be_undone: false,
    })
}
