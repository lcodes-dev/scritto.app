-- A reply's signature and quote, which the reply box and composer keep out of
-- the text being written (shown on request) and send below it.
ALTER TABLE drafts ADD COLUMN below TEXT NOT NULL DEFAULT '';
