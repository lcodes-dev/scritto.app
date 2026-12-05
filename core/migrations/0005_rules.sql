-- "When the sender contains 'figma.com', archive it." Rules run on every new
-- message in the inbox, oldest rule first.
CREATE TABLE rules (
    id TEXT PRIMARY KEY,
    -- "sender", "subject" or "recipients"
    field TEXT NOT NULL,
    contains TEXT NOT NULL,
    -- "archive", "mark_as_read", "trash", "newsletters" or "notifications"
    action TEXT NOT NULL,
    created_at INTEGER NOT NULL
);
