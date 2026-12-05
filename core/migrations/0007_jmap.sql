-- Fastmail accounts sync over JMAP instead of IMAP. Their mail is found by
-- the server's email id, and the email state says what changed since last time.
ALTER TABLE accounts ADD COLUMN jmap_session_address TEXT NOT NULL DEFAULT '';
ALTER TABLE accounts ADD COLUMN jmap_email_state TEXT NOT NULL DEFAULT '';
ALTER TABLE messages ADD COLUMN server_email_id TEXT;
CREATE INDEX messages_by_server_email_id ON messages (account_id, server_email_id);
