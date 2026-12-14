-- The demo's sample to-dos, reminders, lists, notes and connections leave once the demo mail is gone.
-- The sample items the demo mail added were all made at once, so their ids start alike: as the
-- sample Work calendar's id does.
CREATE TEMP VIEW demo_prefix AS
SELECT substr(id, 1, 10) AS prefix FROM calendars
 WHERE calendar_account_id IS NULL AND name = 'Work' AND colour = '#2f6bff'
   AND NOT EXISTS (SELECT 1 FROM accounts WHERE provider = 'demo');
DELETE FROM todos WHERE connection_id IN (SELECT id FROM connections WHERE substr(id, 1, 10) IN (SELECT prefix FROM demo_prefix));
DELETE FROM todos WHERE substr(id, 1, 10) IN (SELECT prefix FROM demo_prefix);
DELETE FROM todo_lists WHERE substr(id, 1, 10) IN (SELECT prefix FROM demo_prefix) AND NOT EXISTS (SELECT 1 FROM todos WHERE todos.list_id = todo_lists.id);
-- To-dos the person wrote in a sample note stay, on their own.
UPDATE todos SET note_id = NULL, note_line = NULL
 WHERE note_id IN (SELECT id FROM notes WHERE substr(id, 1, 10) IN (SELECT prefix FROM demo_prefix))
   AND substr(id, 1, 10) NOT IN (SELECT prefix FROM demo_prefix);
DELETE FROM notes WHERE substr(id, 1, 10) IN (SELECT prefix FROM demo_prefix);
DELETE FROM connections WHERE substr(id, 1, 10) IN (SELECT prefix FROM demo_prefix);
DELETE FROM events WHERE remote_address IS NULL AND substr(id, 1, 10) IN (SELECT prefix FROM demo_prefix);
DELETE FROM events WHERE uid LIKE 'demo-%' AND remote_address IS NULL;
DROP VIEW demo_prefix;
-- The two sample calendars go too, where nothing else was put in them.
DELETE FROM calendars
 WHERE NOT EXISTS (SELECT 1 FROM accounts WHERE provider = 'demo')
   AND calendar_account_id IS NULL
   AND ((name = 'Work' AND colour = '#2f6bff') OR (name = 'Personal' AND colour = '#16a34a'))
   AND NOT EXISTS (SELECT 1 FROM events WHERE events.calendar_id = calendars.id);
