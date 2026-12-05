-- An archived account no longer syncs and has no password kept; its mail stays,
-- read-only, out of the inbox and Today.
ALTER TABLE accounts ADD COLUMN archived_at INTEGER;
