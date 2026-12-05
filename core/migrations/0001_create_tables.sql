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
    -- " anna@example.com marco@example.com ", lowercase, with spaces around each.
    recipient_addresses TEXT NOT NULL DEFAULT '',
    subject TEXT NOT NULL,
    preview TEXT NOT NULL,
    received_at INTEGER NOT NULL,
    is_read INTEGER NOT NULL DEFAULT 0,
    has_attachments INTEGER NOT NULL DEFAULT 0,
    has_remote_images INTEGER NOT NULL DEFAULT 0,
    -- Hidden from the inbox until then (Later).
    later_until INTEGER,
    raw_message_file TEXT NOT NULL
);

CREATE INDEX messages_by_mailbox_newest_first ON messages (mailbox, received_at DESC, is_read);
CREATE INDEX messages_by_conversation ON messages (conversation_id, received_at);
CREATE INDEX messages_by_message_id_header ON messages (account_id, message_id_header);
CREATE INDEX messages_by_server_location ON messages (account_id, server_folder, server_uid);
CREATE INDEX messages_by_sender ON messages (sender_address, received_at);

CREATE VIRTUAL TABLE message_search USING fts5 (
    message_id UNINDEXED,
    sender,
    subject,
    body_text,
    tokenize = 'unicode61 remove_diacritics 2'
);

-- Every change the person makes. 'waiting' ones are still to be sent to the
-- server, 'local' ones never are (Later, sender decisions).
CREATE TABLE pending_changes (
    id TEXT PRIMARY KEY,
    user_action_id TEXT NOT NULL,
    user_action_label TEXT NOT NULL,
    can_be_undone INTEGER NOT NULL,
    -- A message id, or for sender decisions an address or "@domain".
    target TEXT NOT NULL,
    change_kind TEXT NOT NULL,
    value_before TEXT NOT NULL,
    value_after TEXT NOT NULL,
    state TEXT NOT NULL,
    attempts INTEGER NOT NULL DEFAULT 0,
    last_error TEXT,
    created_at INTEGER NOT NULL
);

CREATE INDEX pending_changes_by_state ON pending_changes (state, id);

CREATE TABLE senders_with_images_allowed (
    sender_address TEXT PRIMARY KEY
);

-- "allowed" or "blocked", for an address or a whole "@domain". Mail from a
-- blocked sender is hidden everywhere.
CREATE TABLE sender_decisions (
    sender_or_domain TEXT PRIMARY KEY,
    decision TEXT NOT NULL
);

-- Everyone the person wrote to: never a new sender.
CREATE TABLE people_i_wrote_to (
    email_address TEXT PRIMARY KEY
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
-- added, moved, read, put off until later or deleted.
CREATE TABLE conversations (
    id TEXT PRIMARY KEY,
    account_id TEXT NOT NULL,
    newest_message_id TEXT NOT NULL,
    newest_received_at INTEGER NOT NULL,
    message_count INTEGER NOT NULL,
    unread_count INTEGER NOT NULL,
    is_in_inbox INTEGER NOT NULL,
    has_attachments INTEGER NOT NULL,
    later_until INTEGER,
    -- Where the conversation sorts in the inbox: its newest mail, or when it
    -- comes back from Later. In the future while it is put off.
    shown_at INTEGER NOT NULL
);

CREATE INDEX conversations_in_inbox_newest_first ON conversations (is_in_inbox, shown_at DESC);

CREATE TRIGGER conversation_after_message_added AFTER INSERT ON messages BEGIN
    DELETE FROM conversations WHERE id = NEW.conversation_id;
    INSERT INTO conversations
    SELECT conversation_id, account_id,
           (SELECT id FROM messages AS newest WHERE newest.conversation_id = NEW.conversation_id
              AND newest.mailbox != 'trash' ORDER BY newest.received_at DESC LIMIT 1),
           max(received_at), count(*), sum(NOT is_read), max(mailbox = 'inbox'),
           max(has_attachments), max(later_until), max(max(received_at), coalesce(max(later_until), 0))
    FROM messages WHERE conversation_id = NEW.conversation_id AND mailbox != 'trash'
    GROUP BY conversation_id;
END;

CREATE TRIGGER conversation_after_message_changed AFTER UPDATE OF mailbox, is_read, later_until ON messages BEGIN
    DELETE FROM conversations WHERE id = NEW.conversation_id;
    INSERT INTO conversations
    SELECT conversation_id, account_id,
           (SELECT id FROM messages AS newest WHERE newest.conversation_id = NEW.conversation_id
              AND newest.mailbox != 'trash' ORDER BY newest.received_at DESC LIMIT 1),
           max(received_at), count(*), sum(NOT is_read), max(mailbox = 'inbox'),
           max(has_attachments), max(later_until), max(max(received_at), coalesce(max(later_until), 0))
    FROM messages WHERE conversation_id = NEW.conversation_id AND mailbox != 'trash'
    GROUP BY conversation_id;
END;

CREATE TRIGGER conversation_after_message_deleted AFTER DELETE ON messages BEGIN
    DELETE FROM conversations WHERE id = OLD.conversation_id;
    INSERT INTO conversations
    SELECT conversation_id, account_id,
           (SELECT id FROM messages AS newest WHERE newest.conversation_id = OLD.conversation_id
              AND newest.mailbox != 'trash' ORDER BY newest.received_at DESC LIMIT 1),
           max(received_at), count(*), sum(NOT is_read), max(mailbox = 'inbox'),
           max(has_attachments), max(later_until), max(max(received_at), coalesce(max(later_until), 0))
    FROM messages WHERE conversation_id = OLD.conversation_id AND mailbox != 'trash'
    GROUP BY conversation_id;
END;

-- Logos that senders publish for their domain (BIMI). A domain without a logo
-- is kept with a NULL logo, so it isn't looked up again.
CREATE TABLE brand_logos (
    domain TEXT PRIMARY KEY,
    logo_data_address TEXT
);
