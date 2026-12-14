-- The demo's sample to-dos, reminders, lists, notes and connections leave once the demo mail is gone.
-- The sample items the demo mail added have ids from when it was added: the range it kept in
-- settings, or else the moment of the sample Work calendar's id.
CREATE TEMP VIEW demo_range AS
SELECT first.value AS first_id, last.value AS last_id FROM settings AS first, settings AS last
 WHERE first.name = 'demo_first_id' AND last.name = 'demo_last_id'
   AND NOT EXISTS (SELECT 1 FROM accounts WHERE provider = 'demo')
UNION ALL
SELECT substr(id, 1, 10), substr(id, 1, 10) || '~' FROM calendars
 WHERE calendar_account_id IS NULL AND name = 'Work' AND colour = '#2f6bff'
   AND NOT EXISTS (SELECT 1 FROM accounts WHERE provider = 'demo')
   AND NOT EXISTS (SELECT 1 FROM settings WHERE name = 'demo_first_id');
DELETE FROM todos WHERE connection_id IN (SELECT id FROM connections WHERE EXISTS (SELECT 1 FROM demo_range WHERE id BETWEEN first_id AND last_id));
DELETE FROM todos WHERE EXISTS (SELECT 1 FROM demo_range WHERE id BETWEEN first_id AND last_id);
DELETE FROM todo_lists WHERE EXISTS (SELECT 1 FROM demo_range WHERE id BETWEEN first_id AND last_id) AND NOT EXISTS (SELECT 1 FROM todos WHERE todos.list_id = todo_lists.id);
-- To-dos the person wrote in a sample note stay, on their own.
UPDATE todos SET note_id = NULL, note_line = NULL
 WHERE note_id IN (SELECT id FROM notes WHERE EXISTS (SELECT 1 FROM demo_range WHERE id BETWEEN first_id AND last_id))
   AND NOT EXISTS (SELECT 1 FROM demo_range WHERE todos.id BETWEEN first_id AND last_id);
DELETE FROM notes WHERE EXISTS (SELECT 1 FROM demo_range WHERE id BETWEEN first_id AND last_id);
DELETE FROM connections WHERE EXISTS (SELECT 1 FROM demo_range WHERE id BETWEEN first_id AND last_id);
DELETE FROM events WHERE remote_address IS NULL AND EXISTS (SELECT 1 FROM demo_range WHERE id BETWEEN first_id AND last_id);
DELETE FROM events WHERE uid LIKE 'demo-%' AND remote_address IS NULL;
DROP VIEW demo_range;
DELETE FROM settings WHERE name IN ('demo_first_id', 'demo_last_id') AND NOT EXISTS (SELECT 1 FROM accounts WHERE provider = 'demo');
-- The two sample calendars go too, where nothing else was put in them.
DELETE FROM calendars
 WHERE NOT EXISTS (SELECT 1 FROM accounts WHERE provider = 'demo')
   AND calendar_account_id IS NULL
   AND ((name = 'Work' AND colour = '#2f6bff') OR (name = 'Personal' AND colour = '#16a34a'))
   AND NOT EXISTS (SELECT 1 FROM events WHERE events.calendar_id = calendars.id);
