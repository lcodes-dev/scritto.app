-- What Claude Code and Codex may do with each account's mail. Sending is never allowed.
CREATE TABLE ai_permissions (
    account_id TEXT PRIMARY KEY REFERENCES accounts(id) ON DELETE CASCADE,
    can_read INTEGER NOT NULL DEFAULT 0,
    can_draft INTEGER NOT NULL DEFAULT 0,
    -- Make to-dos and notes from the account's mail.
    can_plan INTEGER NOT NULL DEFAULT 0
);

INSERT INTO ai_permissions (account_id, can_read, can_draft, can_plan)
SELECT id,
    EXISTS (SELECT 1 FROM settings WHERE name = 'mcp_read_mail' AND value = 'on'),
    EXISTS (SELECT 1 FROM settings WHERE name = 'mcp_write_drafts' AND value = 'on'),
    EXISTS (SELECT 1 FROM settings WHERE name = 'mcp_todos' AND value = 'on')
FROM accounts;

INSERT INTO settings (name, value)
SELECT 'ai_read_plans', 'on' FROM settings WHERE name IN ('mcp_todos', 'mcp_calendar') AND value = 'on' LIMIT 1;

DELETE FROM settings WHERE name IN ('mcp_read_mail', 'mcp_write_drafts', 'mcp_todos', 'mcp_calendar');

-- The apps that connected, by the name they gave.
CREATE TABLE ai_apps (
    name TEXT PRIMARY KEY,
    last_used_at INTEGER NOT NULL
);

-- What the apps made, kept 30 days for the person to review or undo.
CREATE TABLE ai_activity (
    id TEXT PRIMARY KEY,
    app_name TEXT NOT NULL,
    happened_at INTEGER NOT NULL,
    -- "Drafted a reply to Marco Rossi"
    summary TEXT NOT NULL,
    -- The subject of the email it is about, or the to-do's title.
    about TEXT NOT NULL,
    -- 'draft', 'todo' or 'note'
    made_kind TEXT NOT NULL,
    made_id TEXT NOT NULL,
    conversation_id TEXT,
    undone_at INTEGER
);

-- A reply an app drafted, shown in the conversation's reply box until used.
ALTER TABLE drafts ADD COLUMN suggested_by TEXT NOT NULL DEFAULT '';
ALTER TABLE drafts ADD COLUMN suggested_text TEXT NOT NULL DEFAULT '';
