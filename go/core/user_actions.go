package core

// Every change the person makes is applied to the local database at once and
// saved as a pending change. Changes to messages wait there for the sync loop
// to send them to the provider; Later, sender decisions and the outbox stay on
// this computer. The same rows give undo: an undo restores the values from before
// and either drops the pending change (not sent yet) or queues the opposite
// one (already sent).

import (
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// UserAction is one thing the person does; Type names it and the fields it
// needs are set.
type UserAction struct {
	Type           string `json:"type"`
	ConversationID string `json:"conversationId,omitempty"`
	Bundle         string `json:"bundle,omitempty"`
	Until          int64  `json:"until,omitempty"`
	TimeLabel      string `json:"timeLabel,omitempty"`
	SenderAddress  string `json:"senderAddress,omitempty"`
	SenderOrDomain string `json:"senderOrDomain,omitempty"`
	DraftID        string `json:"draftId,omitempty"`
	MessageID      string `json:"messageId,omitempty"`
	TodoID         string `json:"todoId,omitempty"`
	NoteID         string `json:"noteId,omitempty"`
	Day            string `json:"day,omitempty"`
	DayLabel       string `json:"dayLabel,omitempty"`
	At             int64  `json:"at,omitempty"`
	EventID        string `json:"eventId,omitempty"`
}

type ActionResult struct {
	// Confirmation is a short text to show, such as "Archived".
	Confirmation string `json:"confirmation,omitempty"`
	CanBeUndone  bool   `json:"canBeUndone"`
	// DraftToReopen is an undone Send: the draft to show in the composer again.
	DraftToReopen string `json:"draftToReopen,omitempty"`
	// ReplyToMessageID is set when a to-do made from an email was ticked off.
	ReplyToMessageID string `json:"replyToMessageId,omitempty"`
	// Service is the service a ticked-off imported to-do came from, whose badge the confirmation shows.
	Service string `json:"service,omitempty"`
}

type ChangeKind string

const (
	SetRead           ChangeKind = "set_read"
	MoveToMailbox     ChangeKind = "move_to_mailbox"
	SetLaterUntil     ChangeKind = "set_later_until"
	SetSenderDecision ChangeKind = "set_sender_decision"
	SetSendAt         ChangeKind = "set_send_at"
	SetTodoDoneAt     ChangeKind = "set_todo_done_at"
	SetTodoDeletedAt  ChangeKind = "set_todo_deleted_at"
	SetTodoDueOn      ChangeKind = "set_todo_due_on"
	SetTodoRemindAt   ChangeKind = "set_todo_remind_at"
	SetEventDeletedAt ChangeKind = "set_event_deleted_at"
	SetNoteDeletedAt  ChangeKind = "set_note_deleted_at"
)

// planningColumns are the kinds that change one column of a to-do, event or note.
var planningColumns = map[ChangeKind][2]string{
	SetTodoDoneAt:     {"todos", "done_at"},
	SetTodoDeletedAt:  {"todos", "deleted_at"},
	SetTodoDueOn:      {"todos", "due_on"},
	SetTodoRemindAt:   {"todos", "remind_at"},
	SetEventDeletedAt: {"events", "deleted_at"},
	SetNoteDeletedAt:  {"notes", "deleted_at"},
}

// staysOnThisComputer: only read and mailbox changes go to the mail server.
// Events of calendars on a server are sent by the calendar sync.
func (kind ChangeKind) staysOnThisComputer() bool {
	return kind != SetRead && kind != MoveToMailbox
}

type userActionRecord struct {
	id          string
	label       string
	canBeUndone bool
}

func newUserActionRecord(label string, canBeUndone bool) userActionRecord {
	return userActionRecord{id: newUlid(), label: label, canBeUndone: canBeUndone}
}

func unixNowText() string {
	return strconv.FormatInt(time.Now().Unix(), 10)
}

func performUserAction(database *sql.DB, action UserAction) (ActionResult, error) {
	var result ActionResult
	err := inTransaction(database, func(transaction *sql.Tx) error {
		var err error
		result, err = performUserActionIn(transaction, action)
		return err
	})
	return result, err
}

func performUserActionIn(transaction *sql.Tx, action UserAction) (ActionResult, error) {
	changeConversation := func(label string, condition string, kind ChangeKind, value string) (ActionResult, error) {
		return changeMessagesOfConversation(transaction, action.ConversationID, label, condition, kind, value)
	}
	switch action.Type {
	case "openConversation":
		return ActionResult{}, markOpenedConversationAsRead(transaction, action.ConversationID)
	case "markConversationAsRead":
		return changeConversation("Marked as read", "NOT is_read", SetRead, "true")
	case "markConversationAsUnread":
		return markNewestReceivedAsUnread(transaction, action.ConversationID)
	case "archiveConversation":
		return changeConversation("Archived", "mailbox = 'inbox'", MoveToMailbox, "archive")
	case "archiveBundle":
		messageIDs, err := inboxMessagesInBundle(transaction, action.Bundle)
		if err != nil {
			return ActionResult{}, err
		}
		return changeWithUndo(transaction, "Archived", messageIDs, MoveToMailbox, "archive")
	case "markBundleAsRead":
		messageIDs, err := queryStrings(transaction, `SELECT messages.id FROM messages
             JOIN conversations ON conversations.id = messages.conversation_id
             WHERE messages.mailbox = 'inbox' AND NOT messages.is_read AND conversations.bundle = ?1`, action.Bundle)
		if err != nil {
			return ActionResult{}, err
		}
		return changeWithUndo(transaction, "Marked as read", messageIDs, SetRead, "true")
	case "moveConversationToInbox":
		return changeConversation("Moved to Inbox", "mailbox IN ('archive', 'trash', 'spam')", MoveToMailbox, "inbox")
	case "moveConversationToSpam":
		return changeConversation("Marked as spam", "mailbox != 'spam' AND mailbox != 'trash'", MoveToMailbox, "spam")
	case "markConversationNotSpam":
		return markConversationNotSpam(transaction, action.ConversationID, action.SenderAddress)
	case "moveConversationToTrash":
		return changeConversation("Moved to Trash", "mailbox != 'trash'", MoveToMailbox, "trash")
	case "putConversationOffUntil":
		if _, err := changeConversation("Later", "mailbox = 'inbox'", SetLaterUntil, strconv.FormatInt(action.Until, 10)); err != nil {
			return ActionResult{}, err
		}
		return ActionResult{Confirmation: "Later: " + action.TimeLabel, CanBeUndone: true}, nil
	case "bringConversationBackFromLater":
		return changeConversation("Back in the inbox", "later_until IS NOT NULL", SetLaterUntil, "")
	case "allowSender":
		return changeWithUndo(transaction, "Allowed", []string{strings.ToLower(action.SenderAddress)}, SetSenderDecision, "allowed")
	case "blockSender":
		return changeWithUndo(transaction, "Blocked", []string{strings.ToLower(action.SenderAddress)}, SetSenderDecision, "blocked")
	case "blockSendersDomain":
		address := action.SenderAddress
		domain := strings.ToLower(address[strings.LastIndex(address, "@")+1:])
		return changeWithUndo(transaction, "Domain blocked", []string{"@" + domain}, SetSenderDecision, "blocked")
	case "unblockSender":
		return changeWithUndo(transaction, "Unblocked", []string{strings.ToLower(action.SenderOrDomain)}, SetSenderDecision, "")
	case "alwaysLoadImagesFromSender":
		_, err := transaction.Exec("INSERT OR IGNORE INTO senders_with_images_allowed (sender_address) VALUES (?1)",
			strings.ToLower(action.SenderAddress))
		return ActionResult{}, err
	case "putSenderInBundle":
		var label string
		switch action.Bundle {
		case "newsletters":
			label = "Moved to Newsletters"
		case "notifications":
			label = "Moved to Notifications"
		default:
			return ActionResult{}, fmt.Errorf("There is no bundle called %s.", action.Bundle)
		}
		return changeWithUndo(transaction, label, []string{strings.ToLower(action.SenderAddress)}, SetSenderDecision, action.Bundle)
	case "sendDraft":
		if err := checkRecipientsOfDraft(transaction, action.DraftID); err != nil {
			return ActionResult{}, err
		}
		if _, err := transaction.Exec("UPDATE drafts SET send_problem = '' WHERE id = ?1", action.DraftID); err != nil {
			return ActionResult{}, err
		}
		sendAt := time.Now().Unix() + secondsToUndoSend
		return changeWithUndo(transaction, "Sending", []string{action.DraftID}, SetSendAt, strconv.FormatInt(sendAt, 10))
	case "stopFollowingUp":
		_, err := transaction.Exec("DELETE FROM follow_ups WHERE message_id = ?1", action.MessageID)
		return ActionResult{}, err
	case "markTodoDone":
		return markTodoDone(transaction, action.TodoID)
	case "markTodoNotDone":
		return changeWithUndo(transaction, "Not done", []string{action.TodoID}, SetTodoDoneAt, "")
	case "deleteTodo":
		return changeWithUndo(transaction, "Deleted", []string{action.TodoID}, SetTodoDeletedAt, unixNowText())
	case "deleteNote":
		return deleteNoteWithItsTodos(transaction, action.NoteID)
	case "moveTodoToDay":
		if _, err := changeWithUndo(transaction, "Moved", []string{action.TodoID}, SetTodoDueOn, action.Day); err != nil {
			return ActionResult{}, err
		}
		return ActionResult{Confirmation: "Moved to " + strings.ToLower(action.DayLabel), CanBeUndone: true}, nil
	case "remindAgainAt":
		if _, err := changeWithUndo(transaction, "Reminder moved", []string{action.TodoID}, SetTodoRemindAt, strconv.FormatInt(action.At, 10)); err != nil {
			return ActionResult{}, err
		}
		return ActionResult{Confirmation: "Reminder: " + action.TimeLabel, CanBeUndone: true}, nil
	case "deleteEvent":
		return changeWithUndo(transaction, "Event deleted", []string{action.EventID}, SetEventDeletedAt, unixNowText())
	case "undoLastAction":
		return undoLastAction(transaction)
	}
	return ActionResult{}, fmt.Errorf("unknown action %q", action.Type)
}

func changeMessagesOfConversation(runner sqlRunner, conversationID string, label string, condition string, kind ChangeKind, value string) (ActionResult, error) {
	messageIDs, err := messagesOfConversation(runner, conversationID, condition)
	if err != nil {
		return ActionResult{}, err
	}
	return changeWithUndo(runner, label, messageIDs, kind, value)
}

// markConversationNotSpam moves it back to the inbox and keeps the sender's mail out of spam
// from now on, unless a decision about the sender was made already; Undo takes back both.
func markConversationNotSpam(runner sqlRunner, conversationID string, senderAddress string) (ActionResult, error) {
	messageIDs, err := messagesOfConversation(runner, conversationID, "mailbox = 'spam'")
	if err != nil {
		return ActionResult{}, err
	}
	userAction := newUserActionRecord("Not spam", true)
	for _, messageID := range messageIDs {
		if err := change(runner, userAction, messageID, MoveToMailbox, "inbox"); err != nil {
			return ActionResult{}, err
		}
	}
	sender := strings.ToLower(senderAddress)
	if sender != "" {
		decision, err := currentValue(runner, sender, SetSenderDecision)
		if err != nil {
			return ActionResult{}, err
		}
		if decision == "" {
			if err := change(runner, userAction, sender, SetSenderDecision, "allowed"); err != nil {
				return ActionResult{}, err
			}
		}
	}
	return ActionResult{Confirmation: userAction.label, CanBeUndone: true}, nil
}

// markOpenedConversationAsRead: opening isn't something to undo, but the read state syncs.
func markOpenedConversationAsRead(runner sqlRunner, conversationID string) error {
	messageIDs, err := messagesOfConversation(runner, conversationID, "NOT is_read")
	if err != nil {
		return err
	}
	quietAction := newUserActionRecord("Opened", false)
	for _, messageID := range messageIDs {
		if err := change(runner, quietAction, messageID, SetRead, "true"); err != nil {
			return err
		}
	}
	return nil
}

// markNewestReceivedAsUnread marks only the newest email not sent by the person.
func markNewestReceivedAsUnread(runner sqlRunner, conversationID string) (ActionResult, error) {
	messageIDs, err := messagesOfConversation(runner, conversationID, "mailbox != 'sent'")
	if err != nil {
		return ActionResult{}, err
	}
	return changeWithUndo(runner, "Marked as unread", messageIDs[:min(len(messageIDs), 1)], SetRead, "false")
}

// markTodoDone offers to reply to the email the to-do was made from.
func markTodoDone(runner sqlRunner, todoID string) (ActionResult, error) {
	var service string
	if _, err := queryOptional(runner, `SELECT connections.service FROM todos JOIN connections ON connections.id = todos.connection_id
             WHERE todos.id = ?1`, []any{todoID}, &service); err != nil {
		return ActionResult{}, err
	}
	label := "Done"
	if service == "todoist" {
		label = "Done in Todoist"
	}
	done, err := changeWithUndo(runner, label, []string{todoID}, SetTodoDoneAt, unixNowText())
	if err != nil {
		return ActionResult{}, err
	}
	done.Service = service
	var fromMessageID sql.NullString
	if _, err := queryOptional(runner, "SELECT from_message_id FROM todos WHERE id = ?1 AND note_id IS NULL",
		[]any{todoID}, &fromMessageID); err != nil {
		return ActionResult{}, err
	}
	done.ReplyToMessageID = fromMessageID.String
	return done, nil
}

// deleteNoteWithItsTodos: the note's to-dos go with it, and come back with it on Undo.
func deleteNoteWithItsTodos(runner sqlRunner, noteID string) (ActionResult, error) {
	now := unixNowText()
	userAction := newUserActionRecord("Note deleted", true)
	if err := change(runner, userAction, noteID, SetNoteDeletedAt, now); err != nil {
		return ActionResult{}, err
	}
	todoIDs, err := queryStrings(runner, "SELECT id FROM todos WHERE note_id = ?1 AND deleted_at IS NULL", noteID)
	if err != nil {
		return ActionResult{}, err
	}
	for _, todoID := range todoIDs {
		if err := change(runner, userAction, todoID, SetTodoDeletedAt, now); err != nil {
			return ActionResult{}, err
		}
	}
	return ActionResult{Confirmation: userAction.label, CanBeUndone: true}, nil
}

// changeByRule is a change a rule makes to a new message. Rules can't be
// undone, but their changes sync like the person's own.
func changeByRule(runner sqlRunner, messageID string, kind ChangeKind, value string) error {
	return change(runner, newUserActionRecord("Rule", false), messageID, kind, value)
}

// messagesOfConversation are the conversation's messages that match condition, newest first.
func messagesOfConversation(runner sqlRunner, conversationID string, condition string) ([]string, error) {
	return queryStrings(runner, "SELECT id FROM messages WHERE conversation_id = ?1 AND "+condition+" ORDER BY received_at DESC",
		conversationID)
}

func inboxMessagesInBundle(runner sqlRunner, bundle string) ([]string, error) {
	return queryStrings(runner, `SELECT messages.id FROM messages
         JOIN conversations ON conversations.id = messages.conversation_id
         WHERE messages.mailbox = 'inbox' AND conversations.bundle = ?1`, bundle)
}

func changeWithUndo(runner sqlRunner, label string, targets []string, kind ChangeKind, valueAfter string) (ActionResult, error) {
	userAction := newUserActionRecord(label, true)
	for _, target := range targets {
		if err := change(runner, userAction, target, kind, valueAfter); err != nil {
			return ActionResult{}, err
		}
	}
	return ActionResult{Confirmation: label, CanBeUndone: true}, nil
}

// change changes one message, or one sender decision, and keeps the change.
func change(runner sqlRunner, userAction userActionRecord, target string, kind ChangeKind, valueAfter string) error {
	valueBefore, err := currentValue(runner, target, kind)
	if err != nil {
		return err
	}
	if valueBefore == valueAfter {
		return nil
	}
	if err := applyChangeLocally(runner, target, kind, valueAfter); err != nil {
		return err
	}
	state := "waiting"
	if kind.staysOnThisComputer() {
		state = "local"
	}
	_, err = runner.Exec(`INSERT INTO pending_changes (id, user_action_id, user_action_label, can_be_undone, target,
                                      change_kind, value_before, value_after, state, created_at)
         VALUES (?1, ?2, ?3, ?4, ?5, ?6, ?7, ?8, ?9, unixepoch())`,
		newUlid(), userAction.id, userAction.label, userAction.canBeUndone, target, string(kind), valueBefore, valueAfter, state)
	return err
}

func currentValue(runner sqlRunner, target string, kind ChangeKind) (string, error) {
	var query string
	switch kind {
	case SetRead:
		query = "SELECT CASE WHEN is_read THEN 'true' ELSE 'false' END FROM messages WHERE id = ?1"
	case MoveToMailbox:
		query = "SELECT mailbox FROM messages WHERE id = ?1"
	case SetLaterUntil:
		query = "SELECT coalesce(CAST(later_until AS TEXT), '') FROM messages WHERE id = ?1"
	case SetSendAt:
		query = "SELECT coalesce(CAST(send_at AS TEXT), '') FROM drafts WHERE id = ?1"
	case SetSenderDecision:
		query = "SELECT coalesce((SELECT decision FROM sender_decisions WHERE sender_or_domain = ?1), '')"
	default:
		tableAndColumn := planningColumns[kind]
		query = fmt.Sprintf("SELECT coalesce(CAST(%s AS TEXT), '') FROM %s WHERE id = ?1", tableAndColumn[1], tableAndColumn[0])
	}
	var value string
	found, err := queryOptional(runner, query, []any{target}, &value)
	if err != nil {
		return "", err
	}
	if !found {
		return "", errors.New("This email no longer exists.")
	}
	return value, nil
}

func applyChangeLocally(runner sqlRunner, target string, kind ChangeKind, value string) error {
	if kind == SetSenderDecision {
		return decideAboutSender(runner, target, value)
	}
	var statement string
	switch kind {
	case SetRead:
		statement = "UPDATE messages SET is_read = (?2 = 'true') WHERE id = ?1"
	case MoveToMailbox:
		statement = "UPDATE messages SET mailbox = ?2 WHERE id = ?1"
	case SetLaterUntil:
		statement = "UPDATE messages SET later_until = CAST(nullif(?2, '') AS INTEGER) WHERE id = ?1"
	case SetSendAt:
		statement = "UPDATE drafts SET send_at = CAST(nullif(?2, '') AS INTEGER) WHERE id = ?1"
	case SetTodoDoneAt:
		// A Todoist task ticked off, or brought back, here is sent to Todoist by the connections' sync.
		statement = `UPDATE todos SET done_at = nullif(?2, ''),
                               imported_state_to_send = CASE WHEN connection_id IN (SELECT id FROM connections WHERE service = 'todoist')
                                   THEN CASE WHEN ?2 = '' THEN 'open' ELSE 'done' END ELSE imported_state_to_send END
             WHERE id = ?1`
	case SetEventDeletedAt:
		// A deleted event of a calendar on a server is deleted there by the calendar sync.
		statement = `UPDATE events SET deleted_at = nullif(?2, ''),
                               needs_upload = (remote_address IS NOT NULL OR needs_upload)
             WHERE id = ?1`
	default:
		tableAndColumn := planningColumns[kind]
		statement = fmt.Sprintf("UPDATE %s SET %s = nullif(?2, '') WHERE id = ?1", tableAndColumn[0], tableAndColumn[1])
	}
	_, err := runner.Exec(statement, target, value)
	return err
}

// secondsUndoReachesBack: Undo takes back only what the person did in the last few minutes.
const secondsUndoReachesBack = 300

type changeToUndo struct {
	changeID    string
	target      string
	kind        ChangeKind
	valueBefore string
	isSent      bool
}

func undoLastAction(runner sqlRunner) (ActionResult, error) {
	var userActionID, label string
	found, err := queryOptional(runner, `SELECT user_action_id, user_action_label FROM pending_changes
             WHERE can_be_undone AND created_at >= unixepoch() - ?1 ORDER BY id DESC LIMIT 1`,
		[]any{secondsUndoReachesBack}, &userActionID, &label)
	if err != nil {
		return ActionResult{}, err
	}
	if !found {
		return ActionResult{Confirmation: "Nothing to undo"}, nil
	}
	rows, err := runner.Query(`SELECT id, target, change_kind, value_before, state = 'sent' FROM pending_changes
         WHERE user_action_id = ?1 ORDER BY id DESC`, userActionID)
	if err != nil {
		return ActionResult{}, err
	}
	var changes []changeToUndo
	for rows.Next() {
		var item changeToUndo
		var kind string
		if err := rows.Scan(&item.changeID, &item.target, &kind, &item.valueBefore, &item.isSent); err != nil {
			rows.Close()
			return ActionResult{}, err
		}
		item.kind = ChangeKind(kind)
		changes = append(changes, item)
	}
	rows.Close()

	undo := newUserActionRecord("Undo", false)
	result := ActionResult{Confirmation: "Undone: " + strings.ToLower(label)}
	for _, item := range changes {
		if item.kind == SetSendAt {
			result.DraftToReopen = item.target
		}
		if item.isSent {
			if _, err := runner.Exec("UPDATE pending_changes SET can_be_undone = 0 WHERE id = ?1", item.changeID); err != nil {
				return ActionResult{}, err
			}
			if err := change(runner, undo, item.target, item.kind, item.valueBefore); err != nil {
				return ActionResult{}, err
			}
			continue
		}
		if err := applyChangeLocally(runner, item.target, item.kind, item.valueBefore); err != nil {
			return ActionResult{}, err
		}
		if _, err := runner.Exec("DELETE FROM pending_changes WHERE id = ?1", item.changeID); err != nil {
			return ActionResult{}, err
		}
	}
	return result, nil
}
