-- Mail saved before Scritto kept who passed DMARC is checked again, a little at each sync.
ALTER TABLE messages ADD COLUMN sender_was_checked INTEGER NOT NULL DEFAULT 0;
UPDATE messages SET sender_was_checked = 1 WHERE sender_is_verified = 1 OR mailbox = 'sent';
-- Senders without a logo are looked up again, as more kinds of website icons are now read.
DELETE FROM brand_logos WHERE logo_data_address IS NULL;
