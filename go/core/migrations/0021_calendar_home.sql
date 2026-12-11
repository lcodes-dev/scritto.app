-- Where the account's calendars are, found once so each sync pass reads the calendars straight away.
ALTER TABLE calendar_accounts ADD COLUMN calendar_home_address TEXT;
