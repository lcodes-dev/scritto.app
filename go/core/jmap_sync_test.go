package core

import "testing"

func TestTheInboxWinsOverOtherMailboxesAndOtherMailboxesCountAsArchived(t *testing.T) {
	mailboxes := serverMailboxes{"inbox": "m1", "archive": "m5"}
	mailbox, _ := mailboxOfEmail(mailboxes, map[string]any{"m5": true, "m1": true})
	expectEqual(t, mailbox, "inbox")
	mailbox, _ = mailboxOfEmail(mailboxes, map[string]any{"receipts": true})
	expectEqual(t, mailbox, "archive")
	_, found := mailboxOfEmail(mailboxes, map[string]any{})
	expectEqual(t, found, false)
}
