-- The sample events the demo mail added stay out of the calendar once the demo mail is gone.
-- Events made in Scritto have a uid of their own; the sample ones used their id.
DELETE FROM events
 WHERE NOT EXISTS (SELECT 1 FROM accounts WHERE provider = 'demo')
   AND remote_address IS NULL
   AND (id = 'demo-holiday' OR (uid = id AND title IN ('Call with Kiko', 'Lunch with Marco', 'Design review', 'Focus: B2B area',
        'Lunch with parents', 'Dentist', 'Gym')));
