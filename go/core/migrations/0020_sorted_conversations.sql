-- Lists walk thousands of conversations, so what sorts a conversation is kept on its row:
-- who its newest email is from, the bundle that sender's mail goes in, and whether they are blocked.
DROP TRIGGER conversation_after_message_added;
DROP TRIGGER conversation_after_message_changed;
DROP TRIGGER conversation_after_message_deleted;
DROP TRIGGER conversation_after_message_moved;
DROP TABLE conversations;

CREATE TABLE conversations (
    id TEXT PRIMARY KEY,
    account_id TEXT NOT NULL,
    newest_message_id TEXT NOT NULL,
    newest_received_at INTEGER NOT NULL,
    message_count INTEGER NOT NULL,
    unread_count INTEGER NOT NULL,
    is_in_inbox INTEGER NOT NULL,
    has_attachments INTEGER NOT NULL,
    later_until INTEGER,
    shown_at INTEGER NOT NULL,
    newest_sender_name TEXT NOT NULL,
    newest_sender_address TEXT NOT NULL,
    bundle TEXT,
    is_from_blocked_sender INTEGER NOT NULL,
    has_mail_outside_spam INTEGER NOT NULL
);

-- How a message's sender sorts it. The person's choice for the sender wins, people they wrote to
-- are never bundled, and otherwise the guess made when the message arrived counts.
CREATE VIEW message_sorting AS
SELECT messages.id AS message_id,
       CASE (SELECT decision FROM sender_decisions WHERE sender_or_domain = messages.sender_address)
           WHEN 'newsletters' THEN 'newsletters'
           WHEN 'notifications' THEN 'notifications'
           WHEN 'allowed' THEN NULL
           ELSE CASE WHEN messages.sender_address IN (SELECT email_address FROM people_i_wrote_to) THEN NULL
                     ELSE messages.bundle_guess END
       END AS bundle,
       EXISTS (SELECT 1 FROM sender_decisions
               WHERE decision = 'blocked'
                 AND sender_or_domain IN (messages.sender_address,
                                          '@' || substr(messages.sender_address, instr(messages.sender_address, '@') + 1)))
           AS is_from_blocked_sender
FROM messages;

-- A conversation's row, worked out from its messages outside the trash.
CREATE VIEW conversation_rows AS
SELECT grouped.id, grouped.account_id, grouped.newest_message_id, grouped.newest_received_at, grouped.message_count,
       grouped.unread_count, grouped.is_in_inbox, grouped.has_attachments, grouped.later_until, grouped.shown_at,
       newest.sender_name, newest.sender_address, message_sorting.bundle, message_sorting.is_from_blocked_sender,
       grouped.has_mail_outside_spam
FROM (SELECT conversation_id AS id, account_id,
             (SELECT id FROM messages AS newest WHERE newest.conversation_id = messages.conversation_id
                AND newest.mailbox != 'trash' ORDER BY newest.received_at DESC LIMIT 1) AS newest_message_id,
             max(received_at) AS newest_received_at, count(*) AS message_count, sum(NOT is_read) AS unread_count,
             max(mailbox = 'inbox') AS is_in_inbox, max(has_attachments) AS has_attachments,
             max(later_until) AS later_until, max(mailbox != 'spam') AS has_mail_outside_spam,
             max(max(received_at), coalesce(max(later_until), 0)) AS shown_at
      FROM messages WHERE mailbox != 'trash' GROUP BY conversation_id) AS grouped
JOIN messages AS newest ON newest.id = grouped.newest_message_id
JOIN message_sorting ON message_sorting.message_id = grouped.newest_message_id;

INSERT INTO conversations SELECT * FROM conversation_rows;

-- Holds everything the counts need, so they never open the rows themselves.
CREATE INDEX conversations_in_inbox_newest_first
    ON conversations (is_in_inbox, shown_at DESC, bundle, is_from_blocked_sender, unread_count, account_id);
CREATE INDEX conversations_by_newest_sender ON conversations (newest_sender_address);
CREATE INDEX conversations_newest_first ON conversations (newest_received_at DESC);

CREATE TRIGGER conversation_after_message_added AFTER INSERT ON messages BEGIN
    DELETE FROM conversations WHERE id = NEW.conversation_id;
    INSERT INTO conversations SELECT * FROM conversation_rows WHERE id = NEW.conversation_id;
END;

CREATE TRIGGER conversation_after_message_changed
AFTER UPDATE OF mailbox, is_read, later_until, bundle_guess, conversation_id ON messages BEGIN
    DELETE FROM conversations WHERE id IN (OLD.conversation_id, NEW.conversation_id);
    INSERT INTO conversations SELECT * FROM conversation_rows WHERE id IN (OLD.conversation_id, NEW.conversation_id);
END;

CREATE TRIGGER conversation_after_message_deleted AFTER DELETE ON messages BEGIN
    DELETE FROM conversations WHERE id = OLD.conversation_id;
    INSERT INTO conversations SELECT * FROM conversation_rows WHERE id = OLD.conversation_id;
END;
