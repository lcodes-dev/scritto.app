-- "newsletters" or "notifications", guessed from the headers when the message
-- arrives. The person's choice for the sender (sender_decisions) wins.
ALTER TABLE messages ADD COLUMN bundle_guess TEXT;

-- Senders the person unsubscribed from with Scritto.
CREATE TABLE unsubscribed_senders (
    sender_address TEXT PRIMARY KEY,
    unsubscribed_at INTEGER NOT NULL
);
