-- Senders the demo mail let in use reserved example domains, which real mail never comes from.
-- Only profiles that had the demo, as its sample Work calendar shows, lose them.
DELETE FROM sender_decisions
 WHERE NOT EXISTS (SELECT 1 FROM accounts WHERE provider = 'demo')
   AND EXISTS (SELECT 1 FROM calendars WHERE calendar_account_id IS NULL AND name = 'Work' AND colour = '#2f6bff')
   AND (sender_or_domain LIKE '%.example' OR sender_or_domain LIKE '%@example.com' OR sender_or_domain LIKE '%@example.net'
        OR sender_or_domain LIKE '%@example.org');
