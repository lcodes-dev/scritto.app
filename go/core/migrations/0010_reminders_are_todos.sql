-- A reminder is a to-do with a time: the old reminders become to-dos due on their day.
INSERT INTO todos (id, title, due_on, remind_at, from_message_id, done_at, created_at)
SELECT id, title, date(remind_at, 'unixepoch', 'localtime'), remind_at, from_message_id, done_at, created_at
FROM reminders;

DELETE FROM pending_changes WHERE change_kind IN ('set_reminder_done_at', 'set_reminder_remind_at');

DROP TABLE reminders;
