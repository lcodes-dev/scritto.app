-- Lists the person makes to group to-dos. There are none at first.
CREATE TABLE todo_lists (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    colour TEXT NOT NULL,
    created_at INTEGER NOT NULL
);

CREATE TABLE todos (
    id TEXT PRIMARY KEY,
    title TEXT NOT NULL,
    notes TEXT NOT NULL DEFAULT '',
    -- A day, as 2026-12-24.
    due_on TEXT,
    remind_at INTEGER,
    list_id TEXT REFERENCES todo_lists(id) ON DELETE SET NULL,
    -- The email it was made from; replying to its conversation ticks it off.
    from_message_id TEXT REFERENCES messages(id) ON DELETE SET NULL,
    done_at INTEGER,
    deleted_at INTEGER,
    created_at INTEGER NOT NULL
);

CREATE TABLE todo_steps (
    id TEXT PRIMARY KEY,
    todo_id TEXT NOT NULL REFERENCES todos(id) ON DELETE CASCADE,
    title TEXT NOT NULL,
    is_done INTEGER NOT NULL DEFAULT 0,
    position INTEGER NOT NULL
);

CREATE TABLE reminders (
    id TEXT PRIMARY KEY,
    title TEXT NOT NULL,
    remind_at INTEGER NOT NULL,
    from_message_id TEXT REFERENCES messages(id) ON DELETE SET NULL,
    done_at INTEGER,
    created_at INTEGER NOT NULL
);

-- A CalDAV server the person signed in to (Google, iCloud, Fastmail or another).
CREATE TABLE calendar_accounts (
    id TEXT PRIMARY KEY,
    provider TEXT NOT NULL,
    server_address TEXT NOT NULL,
    user_name TEXT NOT NULL,
    sync_problem TEXT,
    created_at INTEGER NOT NULL
);

-- Without an account the calendar is only on this computer.
CREATE TABLE calendars (
    id TEXT PRIMARY KEY,
    calendar_account_id TEXT REFERENCES calendar_accounts(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    colour TEXT NOT NULL,
    remote_address TEXT,
    -- Changes whenever anything in the calendar changed on the server.
    remote_version TEXT NOT NULL DEFAULT '',
    is_read_only INTEGER NOT NULL DEFAULT 0,
    is_shown INTEGER NOT NULL DEFAULT 1,
    created_at INTEGER NOT NULL
);

-- Times are Unix seconds. An all-day event starts and ends at midnight UTC of
-- its first day and of the day after its last day.
CREATE TABLE events (
    id TEXT PRIMARY KEY,
    calendar_id TEXT NOT NULL REFERENCES calendars(id) ON DELETE CASCADE,
    uid TEXT NOT NULL,
    title TEXT NOT NULL,
    starts_at INTEGER NOT NULL,
    ends_at INTEGER NOT NULL,
    is_all_day INTEGER NOT NULL DEFAULT 0,
    -- The zone repeats follow; empty for all-day events and floating times.
    time_zone TEXT NOT NULL DEFAULT '',
    location TEXT NOT NULL DEFAULT '',
    notes TEXT NOT NULL DEFAULT '',
    -- The RRULE value; empty when the event happens once.
    repeat_rule TEXT NOT NULL DEFAULT '',
    -- The last moment a repeat can start; NULL repeats forever.
    repeats_until INTEGER,
    -- Starts (as starts_at) of repeats that were removed or changed on their own.
    skipped_starts TEXT NOT NULL DEFAULT '',
    -- A repeat changed on its own: shown as it is, but not editable here.
    is_changed_repeat INTEGER NOT NULL DEFAULT 0,
    alert_minutes_before INTEGER,
    from_message_id TEXT REFERENCES messages(id) ON DELETE SET NULL,
    todo_id TEXT REFERENCES todos(id) ON DELETE SET NULL,
    -- Where the event is kept on the server, and the version Scritto has.
    remote_address TEXT,
    remote_etag TEXT,
    -- The event as the server gave it, so details Scritto doesn't show are kept.
    ical_text TEXT NOT NULL DEFAULT '',
    needs_upload INTEGER NOT NULL DEFAULT 0,
    deleted_at INTEGER,
    updated_at INTEGER NOT NULL
);

CREATE INDEX events_by_time ON events (starts_at);

-- Notifications already shown, as "<reminder, todo or event>:<id>:<time it was for>".
CREATE TABLE shown_notifications (
    notification_id TEXT PRIMARY KEY,
    shown_at INTEGER NOT NULL
);
