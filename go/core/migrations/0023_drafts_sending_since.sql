-- When sending the draft started; set from just before it goes to the server until the sent copy is kept.
ALTER TABLE drafts ADD COLUMN sending_since INTEGER;
