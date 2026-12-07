-- Mail the headers didn't put in a bundle is read once by the on-device model.
ALTER TABLE messages ADD COLUMN checked_by_bundle_model INTEGER NOT NULL DEFAULT 0;
