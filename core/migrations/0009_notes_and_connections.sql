-- Notes are rich text, kept as the editor's document (ProseMirror JSON).
CREATE TABLE notes (
    id TEXT PRIMARY KEY,
    document TEXT NOT NULL,
    -- The first line, and the text of every line, kept for the list and search.
    title TEXT NOT NULL DEFAULT '',
    text TEXT NOT NULL DEFAULT '',
    -- The email the note is about.
    message_id TEXT REFERENCES messages(id) ON DELETE SET NULL,
    deleted_at INTEGER,
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL
);

-- GitHub, Jira, Linear or Todoist, whose open work is imported into To-do.
-- The token is in the keychain.
CREATE TABLE connections (
    id TEXT PRIMARY KEY,
    service TEXT NOT NULL,
    -- Where its API is: the Jira site, or the service's own address.
    server_address TEXT NOT NULL,
    -- The Jira account's email address; empty for the others.
    user_name TEXT NOT NULL DEFAULT '',
    synced_at INTEGER,
    sync_problem TEXT,
    created_at INTEGER NOT NULL
);

-- A checklist item or "TODO:" line of a note: the to-do keeps its place among the note's to-do lines.
ALTER TABLE todos ADD COLUMN note_id TEXT REFERENCES notes(id) ON DELETE CASCADE;
ALTER TABLE todos ADD COLUMN note_line INTEGER;
-- An imported item: its id in the service, and where it opens there.
ALTER TABLE todos ADD COLUMN connection_id TEXT REFERENCES connections(id) ON DELETE CASCADE;
ALTER TABLE todos ADD COLUMN imported_id TEXT;
ALTER TABLE todos ADD COLUMN imported_address TEXT;
-- "GitHub #231", "Linear ENG-418"
ALTER TABLE todos ADD COLUMN imported_label TEXT;
