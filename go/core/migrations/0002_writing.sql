ALTER TABLE accounts ADD COLUMN smtp_host TEXT NOT NULL DEFAULT '';
-- 465 is TLS from the start; any other port switches to TLS with STARTTLS.
ALTER TABLE accounts ADD COLUMN smtp_port INTEGER NOT NULL DEFAULT 465;

-- The addresses mail can be sent from, each with its own signature. Every
-- account has one for its own address.
CREATE TABLE sender_addresses (
    id TEXT PRIMARY KEY,
    account_id TEXT NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    email_address TEXT NOT NULL,
    -- The name people see the mail come from; empty shows only the address.
    display_name TEXT NOT NULL,
    signature TEXT NOT NULL DEFAULT ''
);

INSERT INTO sender_addresses (id, account_id, email_address, display_name)
SELECT id, id, email_address, '' FROM accounts;

-- Emails being written. Once Send is pressed, `send_at` is set: the email
-- waits in the outbox until then, so Undo can still take it back.
CREATE TABLE drafts (
    id TEXT PRIMARY KEY,
    sender_address_id TEXT NOT NULL REFERENCES sender_addresses(id) ON DELETE CASCADE,
    to_addresses TEXT NOT NULL DEFAULT '',
    cc_addresses TEXT NOT NULL DEFAULT '',
    bcc_addresses TEXT NOT NULL DEFAULT '',
    subject TEXT NOT NULL DEFAULT '',
    body TEXT NOT NULL DEFAULT '',
    -- The message this replies to, for the conversation's headers.
    replying_to_message_id TEXT,
    -- Remind the person when nobody replied after this many days; 0 never.
    follow_up_after_days INTEGER NOT NULL DEFAULT 0,
    send_at INTEGER,
    send_problem TEXT NOT NULL DEFAULT '',
    updated_at INTEGER NOT NULL
);

CREATE TABLE draft_attachments (
    id TEXT PRIMARY KEY,
    draft_id TEXT NOT NULL REFERENCES drafts(id) ON DELETE CASCADE,
    file_name TEXT NOT NULL,
    content_type TEXT NOT NULL,
    content BLOB NOT NULL
);

-- Sent messages to bring back when nobody replied by `due_at`.
CREATE TABLE follow_ups (
    message_id TEXT PRIMARY KEY REFERENCES messages(id) ON DELETE CASCADE,
    due_at INTEGER NOT NULL
);
