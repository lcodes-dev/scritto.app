-- Two conversations become one when a message turns out to belong to both
-- (a reply that names messages from each): moving their messages over keeps
-- the list rows of both up to date.
CREATE TRIGGER conversation_after_message_moved AFTER UPDATE OF conversation_id ON messages BEGIN
    DELETE FROM conversations WHERE id IN (OLD.conversation_id, NEW.conversation_id);
    INSERT INTO conversations
    SELECT conversation_id, account_id,
           (SELECT id FROM messages AS newest WHERE newest.conversation_id = grouped.conversation_id
              AND newest.mailbox != 'trash' ORDER BY newest.received_at DESC LIMIT 1),
           max(received_at), count(*), sum(NOT is_read), max(mailbox = 'inbox'),
           max(has_attachments), max(later_until), max(max(received_at), coalesce(max(later_until), 0))
    FROM messages AS grouped
    WHERE conversation_id IN (OLD.conversation_id, NEW.conversation_id) AND mailbox != 'trash'
    GROUP BY conversation_id;
END;
