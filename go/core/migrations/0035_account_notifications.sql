-- The person turned off notifications for the account: its mail, and what
-- came of it, show no notifications.
ALTER TABLE accounts ADD COLUMN notifications_off INTEGER NOT NULL DEFAULT 0;
