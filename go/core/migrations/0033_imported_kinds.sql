-- What an imported item is in its own app: an issue, a pull request, a review requested, a task.
ALTER TABLE todos ADD COLUMN imported_kind TEXT;
-- Review requests were due the day they came in and stayed so; they're undated now.
UPDATE todos SET due_on = NULL WHERE connection_id IN (SELECT id FROM connections WHERE service = 'github');
