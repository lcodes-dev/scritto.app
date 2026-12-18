-- Invitations remember who sent them and whether they ask the person to answer,
-- so the person can accept, answer maybe or decline from the email.
ALTER TABLE invitations ADD COLUMN method TEXT NOT NULL DEFAULT 'REQUEST';
ALTER TABLE invitations ADD COLUMN sequence INTEGER NOT NULL DEFAULT 0;
ALTER TABLE invitations ADD COLUMN organizer_address TEXT NOT NULL DEFAULT '';
ALTER TABLE invitations ADD COLUMN organizer_name TEXT NOT NULL DEFAULT '';
-- my_address is the person's own address among the attendees, '' when they aren't listed.
ALTER TABLE invitations ADD COLUMN my_address TEXT NOT NULL DEFAULT '';
ALTER TABLE invitations ADD COLUMN asks_for_reply INTEGER NOT NULL DEFAULT 0;
-- answer is 'accepted', 'tentative' or 'declined'; NULL until the person answers.
ALTER TABLE invitations ADD COLUMN answer TEXT;

CREATE INDEX invitations_by_uid ON invitations (uid);

-- calendar_reply is the iCalendar answer to an invitation that goes along with the email.
ALTER TABLE drafts ADD COLUMN calendar_reply TEXT NOT NULL DEFAULT '';

-- Invitations saved before are read again from their email, to learn the organizer and attendees.
ALTER TABLE invitations ADD COLUMN needs_reading_again INTEGER NOT NULL DEFAULT 0;
UPDATE invitations SET needs_reading_again = 1;
