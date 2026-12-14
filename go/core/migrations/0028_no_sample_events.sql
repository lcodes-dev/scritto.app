-- The sample events the demo mail added stay out of the calendar once the demo mail is gone.
-- Events made in Scritto have a uid of their own; the sample ones used their id.
DELETE FROM events
 WHERE NOT EXISTS (SELECT 1 FROM accounts WHERE provider = 'demo')
   AND remote_address IS NULL
   AND (id = 'demo-holiday' OR (uid = id AND title IN ('Call with Kiko', 'Lunch with Marco', 'Design review', 'Focus: B2B area',
        'Lunch with parents', 'Dentist', 'Gym')));
-- Their two calendars go too, where nothing else was put in them.
DELETE FROM calendars
 WHERE NOT EXISTS (SELECT 1 FROM accounts WHERE provider = 'demo')
   AND calendar_account_id IS NULL
   AND ((name = 'Work' AND colour = '#2f6bff') OR (name = 'Personal' AND colour = '#16a34a'))
   AND NOT EXISTS (SELECT 1 FROM events WHERE events.calendar_id = calendars.id);
