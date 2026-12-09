-- The meeting a note was started for, from Calendar's "Take notes for this call?".
ALTER TABLE notes ADD COLUMN event_id TEXT REFERENCES events(id) ON DELETE SET NULL;
