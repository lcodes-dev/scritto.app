-- The person paused syncing the account: Scritto leaves its server alone
-- until they resume it.
ALTER TABLE accounts ADD COLUMN sync_paused INTEGER NOT NULL DEFAULT 0;
