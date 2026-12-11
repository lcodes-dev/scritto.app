-- A passage of an email that a to-do, note or event was made from: it stays marked in the email.
CREATE TABLE linked_passages (
    id TEXT PRIMARY KEY,
    message_id TEXT NOT NULL REFERENCES messages(id) ON DELETE CASCADE,
    passage TEXT NOT NULL,
    -- todo, note or event
    kind TEXT NOT NULL,
    item_id TEXT NOT NULL,
    created_at INTEGER NOT NULL
);
CREATE INDEX linked_passages_by_message ON linked_passages(message_id);
