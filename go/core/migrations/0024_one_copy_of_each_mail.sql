-- Gmail could leave the same mail saved twice: once from the inbox and once from All Mail.
-- The first saved copy stays.
CREATE TEMP TABLE later_copies AS
SELECT copy.id FROM messages AS copy
WHERE copy.message_id_header != ''
  AND EXISTS (SELECT 1 FROM messages AS first
              WHERE first.account_id = copy.account_id AND first.message_id_header = copy.message_id_header
                AND first.id < copy.id)
  AND NOT EXISTS (SELECT 1 FROM pending_changes WHERE target = copy.id);
DELETE FROM message_search WHERE message_id IN (SELECT id FROM later_copies);
DELETE FROM messages WHERE id IN (SELECT id FROM later_copies);
DROP TABLE later_copies;
