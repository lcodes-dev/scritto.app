CREATE TABLE accounts (
    id TEXT PRIMARY KEY,
    email_address TEXT NOT NULL,
    display_name TEXT NOT NULL,
    provider TEXT NOT NULL,
    color TEXT NOT NULL,
    created_at INTEGER NOT NULL
);

CREATE TABLE messages (
    id TEXT PRIMARY KEY,
    account_id TEXT NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    mailbox TEXT NOT NULL,
    sender_name TEXT NOT NULL,
    sender_address TEXT NOT NULL,
    recipients TEXT NOT NULL,
    subject TEXT NOT NULL,
    preview TEXT NOT NULL,
    received_at INTEGER NOT NULL,
    is_read INTEGER NOT NULL DEFAULT 0,
    has_attachments INTEGER NOT NULL DEFAULT 0,
    raw_message_file TEXT NOT NULL
);

CREATE INDEX messages_by_mailbox_newest_first ON messages (mailbox, received_at DESC, is_read);

CREATE VIRTUAL TABLE message_search USING fts5 (
    message_id UNINDEXED,
    sender,
    subject,
    body_text,
    tokenize = 'unicode61 remove_diacritics 2'
);

CREATE TABLE pending_changes (
    id TEXT PRIMARY KEY,
    user_action_id TEXT NOT NULL,
    user_action_label TEXT NOT NULL,
    can_be_undone INTEGER NOT NULL,
    message_id TEXT NOT NULL REFERENCES messages(id) ON DELETE CASCADE,
    change_kind TEXT NOT NULL,
    value_before TEXT NOT NULL,
    value_after TEXT NOT NULL,
    state TEXT NOT NULL DEFAULT 'waiting',
    attempts INTEGER NOT NULL DEFAULT 0,
    last_error TEXT,
    created_at INTEGER NOT NULL
);

CREATE INDEX pending_changes_by_state ON pending_changes (state, id);
