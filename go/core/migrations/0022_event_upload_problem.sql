-- Why the calendar server refused the event's last change; empty when it took it.
ALTER TABLE events ADD COLUMN upload_problem TEXT NOT NULL DEFAULT '';
