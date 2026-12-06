//! Every change the person makes is applied to the local database at once and
//! saved as a pending change. Changes to messages wait there for the sync loop
//! to send them to the provider; Later, sender decisions and the outbox stay on
//! this computer. The same rows give undo: an undo restores the values from before
//! and either drops the pending change (not sent yet) or queues the opposite
//! one (already sent).

use anyhow::{Result, bail};
use rusqlite::types::{FromSql, FromSqlError, FromSqlResult, ValueRef};
use rusqlite::{Connection, OptionalExtension, Transaction, params};
use serde::{Deserialize, Serialize};
use ts_rs::TS;
use ulid::Ulid;

use crate::bundles::BUNDLE_OF_NEWEST;
use crate::outbox::SECONDS_TO_UNDO_SEND;

#[derive(Debug, Clone, PartialEq, Deserialize, TS)]
#[serde(tag = "type", rename_all = "camelCase", rename_all_fields = "camelCase")]
#[ts(export)]
pub enum UserAction {
    OpenConversation {
        conversation_id: String,
    },
    MarkConversationAsRead {
        conversation_id: String,
    },
    MarkConversationAsUnread {
        conversation_id: String,
    },
    ArchiveConversation {
        conversation_id: String,
    },
    /// Archives every conversation of the inbox in a bundle: "newsletters" or "notifications".
    ArchiveBundle {
        bundle: String,
    },
    MoveConversationToInbox {
        conversation_id: String,
    },
    MoveConversationToTrash {
        conversation_id: String,
    },
    /// Hides the conversation from the inbox until `until` (Unix seconds).
    PutConversationOffUntil {
        conversation_id: String,
        #[ts(type = "number")]
        until: i64,
        /// Shown in the confirmation: "Tomorrow, 09:00".
        time_label: String,
    },
    BringConversationBackFromLater {
        conversation_id: String,
    },
    AllowSender {
        sender_address: String,
    },
    /// Hides all mail from this sender, old mail too.
    BlockSender {
        sender_address: String,
    },
    /// Hides all mail from the sender's whole domain.
    BlockSendersDomain {
        sender_address: String,
    },
    /// Shows a blocked sender's mail again: an address, or "@domain" for a whole domain.
    UnblockSender {
        sender_or_domain: String,
    },
    AlwaysLoadImagesFromSender {
        sender_address: String,
    },
    /// Bundles all mail from this sender, old mail too: "newsletters" or "notifications".
    PutSenderInBundle {
        sender_address: String,
        bundle: String,
    },
    /// Puts the draft in the outbox; it leaves after a few seconds, unless undone.
    SendDraft {
        draft_id: String,
    },
    /// No more reminder that nobody replied to this sent message.
    StopFollowingUp {
        message_id: String,
    },
    MarkTodoDone {
        todo_id: String,
    },
    MarkTodoNotDone {
        todo_id: String,
    },
    DeleteTodo {
        todo_id: String,
    },
    /// Deletes the note and the to-dos of its lines.
    DeleteNote {
        note_id: String,
    },
    /// Moves the to-do to another day, such as tomorrow.
    MoveTodoToDay {
        todo_id: String,
        day: String,
        /// Shown in the confirmation: "Tomorrow".
        day_label: String,
    },
    /// Moves a to-do's reminder to another time, such as in an hour.
    RemindAgainAt {
        todo_id: String,
        #[ts(type = "number")]
        at: i64,
        /// Shown in the confirmation: "Today, 11:30".
        time_label: String,
    },
    DeleteEvent {
        event_id: String,
    },
    UndoLastAction,
}

#[derive(Debug, Clone, Default, PartialEq, Serialize, TS)]
#[serde(rename_all = "camelCase")]
#[ts(export)]
pub struct ActionResult {
    /// A short confirmation to show, such as "Archived".
    pub confirmation: Option<String>,
    pub can_be_undone: bool,
    /// An undone Send: the draft to show in the composer again.
    pub draft_to_reopen: Option<String>,
    /// A to-do made from an email was ticked off: the email to offer a reply to.
    pub reply_to_message_id: Option<String>,
}

#[derive(Debug, Clone, Copy, PartialEq)]
pub enum ChangeKind {
    SetRead,
    MoveToMailbox,
    SetLaterUntil,
    SetSenderDecision,
    SetSendAt,
    SetTodoDoneAt,
    SetTodoDeletedAt,
    SetTodoDueOn,
    SetTodoRemindAt,
    SetEventDeletedAt,
    SetNoteDeletedAt,
}

/// The kinds that change one column of a to-do, event or note, as (table, column).
const PLANNING_COLUMNS: [(ChangeKind, &str, &str, &str); 6] = [
    (ChangeKind::SetTodoDoneAt, "set_todo_done_at", "todos", "done_at"),
    (
        ChangeKind::SetTodoDeletedAt,
        "set_todo_deleted_at",
        "todos",
        "deleted_at",
    ),
    (ChangeKind::SetTodoDueOn, "set_todo_due_on", "todos", "due_on"),
    (ChangeKind::SetTodoRemindAt, "set_todo_remind_at", "todos", "remind_at"),
    (
        ChangeKind::SetEventDeletedAt,
        "set_event_deleted_at",
        "events",
        "deleted_at",
    ),
    (
        ChangeKind::SetNoteDeletedAt,
        "set_note_deleted_at",
        "notes",
        "deleted_at",
    ),
];

fn planning_column(kind: ChangeKind) -> Option<(&'static str, &'static str, &'static str)> {
    PLANNING_COLUMNS
        .iter()
        .find(|(planning_kind, ..)| *planning_kind == kind)
        .map(|(_, name, table, column)| (*name, *table, *column))
}

impl ChangeKind {
    pub fn as_str(self) -> &'static str {
        match self {
            ChangeKind::SetRead => "set_read",
            ChangeKind::MoveToMailbox => "move_to_mailbox",
            ChangeKind::SetLaterUntil => "set_later_until",
            ChangeKind::SetSenderDecision => "set_sender_decision",
            ChangeKind::SetSendAt => "set_send_at",
            planning => planning_column(planning).map_or("", |(name, ..)| name),
        }
    }

    /// Only read and mailbox changes go to the mail server. Events of calendars
    /// on a server are sent by the calendar sync.
    fn stays_on_this_computer(self) -> bool {
        !matches!(self, ChangeKind::SetRead | ChangeKind::MoveToMailbox)
    }
}

impl FromSql for ChangeKind {
    fn column_result(value: ValueRef) -> FromSqlResult<Self> {
        match value.as_str()? {
            "set_read" => Ok(ChangeKind::SetRead),
            "move_to_mailbox" => Ok(ChangeKind::MoveToMailbox),
            "set_later_until" => Ok(ChangeKind::SetLaterUntil),
            "set_sender_decision" => Ok(ChangeKind::SetSenderDecision),
            "set_send_at" => Ok(ChangeKind::SetSendAt),
            name => PLANNING_COLUMNS
                .iter()
                .find(|(_, planning_name, ..)| *planning_name == name)
                .map(|(kind, ..)| *kind)
                .ok_or(FromSqlError::InvalidType),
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
                change(&transaction, &quiet_action, &message_id, ChangeKind::SetRead, "true")?;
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
        UserAction::ArchiveBundle { bundle } => {
            let message_ids = inbox_messages_in_bundle(&transaction, &bundle)?;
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
        UserAction::PutConversationOffUntil {
            conversation_id,
            until,
            time_label,
        } => {
            let message_ids = messages_of_conversation(&transaction, &conversation_id, "mailbox = 'inbox'")?;
            let until = until.to_string();
            change_with_undo(&transaction, "Later", &message_ids, ChangeKind::SetLaterUntil, &until)?;
            ActionResult {
                confirmation: Some(format!("Later: {time_label}")),
                can_be_undone: true,
                ..ActionResult::default()
            }
        }
        UserAction::BringConversationBackFromLater { conversation_id } => {
            let message_ids = messages_of_conversation(&transaction, &conversation_id, "later_until IS NOT NULL")?;
            change_with_undo(
                &transaction,
                "Back in the inbox",
                &message_ids,
                ChangeKind::SetLaterUntil,
                "",
            )?
        }
        UserAction::AllowSender { sender_address } => {
            let sender = [sender_address.to_lowercase()];
            change_with_undo(
                &transaction,
                "Allowed",
                &sender,
                ChangeKind::SetSenderDecision,
                "allowed",
            )?
        }
        UserAction::BlockSender { sender_address } => {
            let sender = [sender_address.to_lowercase()];
            change_with_undo(
                &transaction,
                "Blocked",
                &sender,
                ChangeKind::SetSenderDecision,
                "blocked",
            )?
        }
        UserAction::BlockSendersDomain { sender_address } => {
            let domain = sender_address.rsplit('@').next().unwrap_or_default().to_lowercase();
            let domain = [format!("@{domain}")];
            change_with_undo(
                &transaction,
                "Domain blocked",
                &domain,
                ChangeKind::SetSenderDecision,
                "blocked",
            )?
        }
        UserAction::UnblockSender { sender_or_domain } => {
            let sender = [sender_or_domain.to_lowercase()];
            change_with_undo(&transaction, "Unblocked", &sender, ChangeKind::SetSenderDecision, "")?
        }
        UserAction::AlwaysLoadImagesFromSender { sender_address } => {
            transaction.execute(
                "INSERT OR IGNORE INTO senders_with_images_allowed (sender_address) VALUES (?1)",
                params![sender_address.to_lowercase()],
            )?;
            ActionResult::default()
        }
        UserAction::PutSenderInBundle { sender_address, bundle } => {
            let label = match bundle.as_str() {
                "newsletters" => "Moved to Newsletters",
                "notifications" => "Moved to Notifications",
                _ => bail!("There is no bundle called {bundle}."),
            };
            let sender = [sender_address.to_lowercase()];
            change_with_undo(&transaction, label, &sender, ChangeKind::SetSenderDecision, &bundle)?
        }
        UserAction::SendDraft { draft_id } => {
            transaction.execute("UPDATE drafts SET send_problem = '' WHERE id = ?1", params![draft_id])?;
            let send_at = jiff::Timestamp::now().as_second() + SECONDS_TO_UNDO_SEND;
            change_with_undo(
                &transaction,
                "Sending",
                &[draft_id],
                ChangeKind::SetSendAt,
                &send_at.to_string(),
            )?
        }
        UserAction::StopFollowingUp { message_id } => {
            transaction.execute("DELETE FROM follow_ups WHERE message_id = ?1", params![message_id])?;
            ActionResult::default()
        }
        UserAction::MarkTodoDone { todo_id } => {
            let now = jiff::Timestamp::now().as_second().to_string();
            let done = change_with_undo(
                &transaction,
                "Done",
                &[todo_id.clone()],
                ChangeKind::SetTodoDoneAt,
                &now,
            )?;
            ActionResult {
                reply_to_message_id: transaction
                    .query_row(
                        "SELECT from_message_id FROM todos WHERE id = ?1 AND note_id IS NULL",
                        params![todo_id],
                        |row| row.get(0),
                    )
                    .optional()?
                    .flatten(),
                ..done
            }
        }
        UserAction::MarkTodoNotDone { todo_id } => {
            change_with_undo(&transaction, "Not done", &[todo_id], ChangeKind::SetTodoDoneAt, "")?
        }
        UserAction::DeleteTodo { todo_id } => {
            let now = jiff::Timestamp::now().as_second().to_string();
            change_with_undo(&transaction, "Deleted", &[todo_id], ChangeKind::SetTodoDeletedAt, &now)?
        }
        UserAction::DeleteNote { note_id } => {
            let now = jiff::Timestamp::now().as_second().to_string();
            let user_action = UserActionRecord::new("Note deleted", true);
            change(&transaction, &user_action, &note_id, ChangeKind::SetNoteDeletedAt, &now)?;
            let mut statement =
                transaction.prepare("SELECT id FROM todos WHERE note_id = ?1 AND deleted_at IS NULL")?;
            let todo_ids = statement
                .query_map(params![note_id], |row| row.get::<_, String>(0))?
                .collect::<rusqlite::Result<Vec<_>>>()?;
            drop(statement);
            for todo_id in todo_ids {
                change(&transaction, &user_action, &todo_id, ChangeKind::SetTodoDeletedAt, &now)?;
            }
            ActionResult {
                confirmation: Some(user_action.label.to_owned()),
                can_be_undone: true,
                ..ActionResult::default()
            }
        }
        UserAction::MoveTodoToDay {
            todo_id,
            day,
            day_label,
        } => {
            change_with_undo(&transaction, "Moved", &[todo_id], ChangeKind::SetTodoDueOn, &day)?;
            ActionResult {
                confirmation: Some(format!("Moved to {}", day_label.to_lowercase())),
                can_be_undone: true,
                ..ActionResult::default()
            }
        }
        UserAction::RemindAgainAt {
            todo_id,
            at,
            time_label,
        } => {
            let at = at.to_string();
            change_with_undo(
                &transaction,
                "Reminder moved",
                &[todo_id],
                ChangeKind::SetTodoRemindAt,
                &at,
            )?;
            ActionResult {
                confirmation: Some(format!("Reminder: {time_label}")),
                can_be_undone: true,
                ..ActionResult::default()
            }
        }
        UserAction::DeleteEvent { event_id } => {
            let now = jiff::Timestamp::now().as_second().to_string();
            change_with_undo(
                &transaction,
                "Event deleted",
                &[event_id],
                ChangeKind::SetEventDeletedAt,
                &now,
            )?
        }
        UserAction::UndoLastAction => undo_last_action(&transaction)?,
    };
    transaction.commit()?;
    Ok(result)
}

/// The conversation's messages that match `condition`, newest first.
/// A change a rule makes to a new message. Rules can't be undone, but their
/// changes sync like the person's own.
pub fn change_by_rule(connection: &Connection, message_id: &str, kind: ChangeKind, value: &str) -> Result<()> {
    change(
        connection,
        &UserActionRecord::new("Rule", false),
        message_id,
        kind,
        value,
    )
}

fn messages_of_conversation(transaction: &Transaction, conversation_id: &str, condition: &str) -> Result<Vec<String>> {
    let mut statement = transaction.prepare(&format!(
        "SELECT id FROM messages WHERE conversation_id = ?1 AND {condition} ORDER BY received_at DESC"
    ))?;
    let message_ids = statement
        .query_map(params![conversation_id], |row| row.get(0))?
        .collect::<rusqlite::Result<Vec<String>>>()?;
    Ok(message_ids)
}

fn inbox_messages_in_bundle(transaction: &Transaction, bundle: &str) -> Result<Vec<String>> {
    let mut statement = transaction.prepare(&format!(
        "SELECT messages.id FROM messages
         JOIN conversations ON conversations.id = messages.conversation_id
         JOIN messages AS newest ON newest.id = conversations.newest_message_id
         WHERE messages.mailbox = 'inbox' AND {BUNDLE_OF_NEWEST} = ?1"
    ))?;
    let message_ids = statement
        .query_map(params![bundle], |row| row.get(0))?
        .collect::<rusqlite::Result<Vec<String>>>()?;
    Ok(message_ids)
}

fn change_with_undo(
    transaction: &Transaction,
    label: &'static str,
    targets: &[String],
    kind: ChangeKind,
    value_after: &str,
) -> Result<ActionResult> {
    let user_action = UserActionRecord::new(label, true);
    for target in targets {
        change(transaction, &user_action, target, kind, value_after)?;
    }
    Ok(ActionResult {
        confirmation: Some(label.to_owned()),
        can_be_undone: true,
        ..ActionResult::default()
    })
}

/// Changes one message, or one sender decision, and keeps the change.
fn change(
    connection: &Connection,
    user_action: &UserActionRecord,
    target: &str,
    kind: ChangeKind,
    value_after: &str,
) -> Result<()> {
    let value_before = current_value(connection, target, kind)?;
    if value_before == value_after {
        return Ok(());
    }
    apply_change_locally(connection, target, kind, value_after)?;
    connection.execute(
        "INSERT INTO pending_changes (id, user_action_id, user_action_label, can_be_undone, target,
                                      change_kind, value_before, value_after, state, created_at)
         VALUES (?1, ?2, ?3, ?4, ?5, ?6, ?7, ?8, ?9, unixepoch())",
        params![
            Ulid::generate().to_string(),
            user_action.id,
            user_action.label,
            user_action.can_be_undone,
            target,
            kind.as_str(),
            value_before,
            value_after,
            if kind.stays_on_this_computer() {
                "local"
            } else {
                "waiting"
            }
        ],
    )?;
    Ok(())
}

fn current_value(connection: &Connection, target: &str, kind: ChangeKind) -> Result<String> {
    let query = match kind {
        ChangeKind::SetRead => "SELECT CASE WHEN is_read THEN 'true' ELSE 'false' END FROM messages WHERE id = ?1",
        ChangeKind::MoveToMailbox => "SELECT mailbox FROM messages WHERE id = ?1",
        ChangeKind::SetLaterUntil => "SELECT coalesce(CAST(later_until AS TEXT), '') FROM messages WHERE id = ?1",
        ChangeKind::SetSendAt => "SELECT coalesce(CAST(send_at AS TEXT), '') FROM drafts WHERE id = ?1",
        ChangeKind::SetSenderDecision => {
            "SELECT coalesce((SELECT decision FROM sender_decisions WHERE sender_or_domain = ?1), '')"
        }
        planning => {
            let (_, table, column) = planning_column(planning).unwrap_or_default();
            &format!("SELECT coalesce(CAST({column} AS TEXT), '') FROM {table} WHERE id = ?1")
        }
    };
    match connection
        .query_row(query, params![target], |row| row.get(0))
        .optional()?
    {
        Some(value) => Ok(value),
        None => bail!("This email no longer exists."),
    }
}

fn apply_change_locally(connection: &Connection, target: &str, kind: ChangeKind, value: &str) -> Result<()> {
    if kind == ChangeKind::SetSenderDecision && value.is_empty() {
        connection.execute(
            "DELETE FROM sender_decisions WHERE sender_or_domain = ?1",
            params![target],
        )?;
        return Ok(());
    }
    let statement = match kind {
        ChangeKind::SetRead => "UPDATE messages SET is_read = (?2 = 'true') WHERE id = ?1",
        ChangeKind::MoveToMailbox => "UPDATE messages SET mailbox = ?2 WHERE id = ?1",
        ChangeKind::SetLaterUntil => "UPDATE messages SET later_until = CAST(nullif(?2, '') AS INTEGER) WHERE id = ?1",
        ChangeKind::SetSendAt => "UPDATE drafts SET send_at = CAST(nullif(?2, '') AS INTEGER) WHERE id = ?1",
        ChangeKind::SetSenderDecision => {
            "INSERT INTO sender_decisions (sender_or_domain, decision) VALUES (?1, ?2)
             ON CONFLICT (sender_or_domain) DO UPDATE SET decision = ?2"
        }
        // A deleted event of a calendar on a server is deleted there by the calendar sync.
        ChangeKind::SetEventDeletedAt => {
            "UPDATE events SET deleted_at = nullif(?2, ''),
                               needs_upload = (remote_address IS NOT NULL OR needs_upload)
             WHERE id = ?1"
        }
        planning => {
            let (_, table, column) = planning_column(planning).unwrap_or_default();
            &format!("UPDATE {table} SET {column} = nullif(?2, '') WHERE id = ?1")
        }
    };
    connection.execute(statement, params![target, value])?;
    Ok(())
}

struct ChangeToUndo {
    change_id: String,
    target: String,
    kind: ChangeKind,
    value_before: String,
    is_sent: bool,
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
            ..ActionResult::default()
        });
    };

    let mut statement = transaction.prepare(
        "SELECT id, target, change_kind, value_before, state = 'sent' FROM pending_changes
         WHERE user_action_id = ?1 ORDER BY id DESC",
    )?;
    let changes = statement
        .query_map(params![user_action_id], |row| {
            Ok(ChangeToUndo {
                change_id: row.get(0)?,
                target: row.get(1)?,
                kind: row.get(2)?,
                value_before: row.get(3)?,
                is_sent: row.get(4)?,
            })
        })?
        .collect::<rusqlite::Result<Vec<_>>>()?;

    let undo = UserActionRecord::new("Undo", false);
    let mut draft_to_reopen = None;
    for change_to_undo in changes {
        if change_to_undo.kind == ChangeKind::SetSendAt {
            draft_to_reopen = Some(change_to_undo.target.clone());
        }
        if change_to_undo.is_sent {
            transaction.execute(
                "UPDATE pending_changes SET can_be_undone = 0 WHERE id = ?1",
                params![change_to_undo.change_id],
            )?;
            change(
                transaction,
                &undo,
                &change_to_undo.target,
                change_to_undo.kind,
                &change_to_undo.value_before,
            )?;
        } else {
            apply_change_locally(
                transaction,
                &change_to_undo.target,
                change_to_undo.kind,
                &change_to_undo.value_before,
            )?;
            transaction.execute(
                "DELETE FROM pending_changes WHERE id = ?1",
                params![change_to_undo.change_id],
            )?;
        }
    }
    Ok(ActionResult {
        confirmation: Some(format!("Undone: {}", label.to_lowercase())),
        can_be_undone: false,
        draft_to_reopen,
        reply_to_message_id: None,
    })
}
