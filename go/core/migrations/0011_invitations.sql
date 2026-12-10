-- Events that came by email as calendar invitations, until added to a calendar.
CREATE TABLE invitations (
    id TEXT PRIMARY KEY,
    message_id TEXT NOT NULL REFERENCES messages(id) ON DELETE CASCADE,
    -- The event's UID: once a calendar has an event with it, the invitation is no longer shown.
    uid TEXT NOT NULL,
    title TEXT NOT NULL,
    starts_at INTEGER NOT NULL,
    ends_at INTEGER NOT NULL,
    is_all_day INTEGER NOT NULL,
    location TEXT NOT NULL DEFAULT ''
);

CREATE INDEX invitations_by_start ON invitations (starts_at);
