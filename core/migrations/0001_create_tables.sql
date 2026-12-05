CREATE TABLE accounts (
    id TEXT PRIMARY KEY,
    email_address TEXT NOT NULL,
    display_name TEXT NOT NULL,
    provider TEXT NOT NULL,
    imap_host TEXT NOT NULL DEFAULT '',
    imap_port INTEGER NOT NULL DEFAULT 993,
    sign_in_name TEXT NOT NULL DEFAULT '',
    color TEXT NOT NULL,
    sync_problem TEXT NOT NULL DEFAULT '',
    last_synced_at INTEGER,
    created_at INTEGER NOT NULL
);

CREATE TABLE server_folders (
    account_id TEXT NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    mailbox TEXT NOT NULL,
    -- Gmail's All Mail: holds a second copy of messages in the other folders.
    keeps_copies_of_other_folders INTEGER NOT NULL DEFAULT 0,
    uid_validity INTEGER NOT NULL DEFAULT 0,
    next_uid INTEGER NOT NULL DEFAULT 0,
    message_count INTEGER NOT NULL DEFAULT 0,
    highest_change_number INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (account_id, name)
);

CREATE TABLE messages (
    id TEXT PRIMARY KEY,
    account_id TEXT NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    conversation_id TEXT NOT NULL,
    mailbox TEXT NOT NULL,
    server_folder TEXT,
    server_uid INTEGER,
    message_id_header TEXT NOT NULL,
    replied_to_message_ids TEXT NOT NULL,
    sender_name TEXT NOT NULL,
    sender_address TEXT NOT NULL,
    recipients TEXT NOT NULL,
    subject TEXT NOT NULL,
    preview TEXT NOT NULL,
    received_at INTEGER NOT NULL,
    is_read INTEGER NOT NULL DEFAULT 0,
    has_attachments INTEGER NOT NULL DEFAULT 0,
    has_remote_images INTEGER NOT NULL DEFAULT 0,
    raw_message_file TEXT NOT NULL
);

CREATE INDEX messages_by_mailbox_newest_first ON messages (mailbox, received_at DESC, is_read);
CREATE INDEX messages_by_conversation ON messages (conversation_id, received_at);
CREATE INDEX messages_by_message_id_header ON messages (account_id, message_id_header);
CREATE INDEX messages_by_server_location ON messages (account_id, server_folder, server_uid);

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

CREATE TABLE senders_with_images_allowed (
    sender_address TEXT PRIMARY KEY
);

-- Every Message-ID a conversation contains or refers to, so replies, originals
-- and siblings find the same conversation in whatever order they arrive.
CREATE TABLE conversation_message_ids (
    account_id TEXT NOT NULL,
    message_id_header TEXT NOT NULL,
    conversation_id TEXT NOT NULL,
    PRIMARY KEY (account_id, message_id_header)
);

-- One row per conversation with at least one message outside the trash, for
-- fast lists. The triggers below keep it up to date whenever a message is
-- added, moved, read or deleted.
CREATE TABLE conversations (
    id TEXT PRIMARY KEY,
    account_id TEXT NOT NULL,
    newest_message_id TEXT NOT NULL,
    newest_received_at INTEGER NOT NULL,
    message_count INTEGER NOT NULL,
    unread_count INTEGER NOT NULL,
    is_in_inbox INTEGER NOT NULL,
    has_attachments INTEGER NOT NULL
);

CREATE INDEX conversations_in_inbox_newest_first ON conversations (is_in_inbox, newest_received_at DESC);

CREATE TRIGGER conversation_after_message_added AFTER INSERT ON messages BEGIN
    DELETE FROM conversations WHERE id = NEW.conversation_id;
    INSERT INTO conversations SELECT conversation_id, account_id, id, max(received_at), count(*), sum(NOT is_read),
                                     max(mailbox = 'inbox'), max(has_attachments)
                              FROM messages WHERE conversation_id = NEW.conversation_id AND mailbox != 'trash'
                              GROUP BY conversation_id;
END;

CREATE TRIGGER conversation_after_message_changed AFTER UPDATE OF mailbox, is_read ON messages BEGIN
    DELETE FROM conversations WHERE id = NEW.conversation_id;
    INSERT INTO conversations SELECT conversation_id, account_id, id, max(received_at), count(*), sum(NOT is_read),
                                     max(mailbox = 'inbox'), max(has_attachments)
                              FROM messages WHERE conversation_id = NEW.conversation_id AND mailbox != 'trash'
                              GROUP BY conversation_id;
END;

CREATE TRIGGER conversation_after_message_deleted AFTER DELETE ON messages BEGIN
    DELETE FROM conversations WHERE id = OLD.conversation_id;
    INSERT INTO conversations SELECT conversation_id, account_id, id, max(received_at), count(*), sum(NOT is_read),
                                     max(mailbox = 'inbox'), max(has_attachments)
                              FROM messages WHERE conversation_id = OLD.conversation_id AND mailbox != 'trash'
                              GROUP BY conversation_id;
END;
