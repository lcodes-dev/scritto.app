-- What the person did to an imported to-do that its service hasn't been told yet: 'done' or 'open'.
ALTER TABLE todos ADD COLUMN imported_state_to_send TEXT;

-- The last copy of an imported item's page, shown while its service can't be reached.
CREATE TABLE work_item_copies (
    todo_id TEXT PRIMARY KEY REFERENCES todos(id) ON DELETE CASCADE,
    item TEXT NOT NULL,
    saved_at INTEGER NOT NULL
);

-- Comments written while the service couldn't be reached, sent at its next sync.
CREATE TABLE waiting_comments (
    id TEXT PRIMARY KEY,
    todo_id TEXT NOT NULL REFERENCES todos(id) ON DELETE CASCADE,
    body TEXT NOT NULL,
    created_at INTEGER NOT NULL
);
