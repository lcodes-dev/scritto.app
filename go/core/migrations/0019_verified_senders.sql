-- The email passed DMARC, so its domain's logo may show beside it.
ALTER TABLE messages ADD COLUMN sender_is_verified INTEGER NOT NULL DEFAULT 0;
