package core

import "testing"

func TestFoldersAreRecognisedBySpecialUseOrByTheirUsualNames(t *testing.T) {
	check := func(name string, attributes []string, mailbox string, keepsCopies bool, found bool) {
		t.Helper()
		gotMailbox, gotKeepsCopies, gotFound := mailboxOfFolder(name, attributes)
		if gotMailbox != mailbox || gotKeepsCopies != keepsCopies || gotFound != found {
			t.Errorf("%s: %s %v %v", name, gotMailbox, gotKeepsCopies, gotFound)
		}
	}
	check("INBOX", nil, "inbox", false, true)
	check("[Gmail]/All Mail", []string{`\All`}, "archive", true, true)
	check("Deleted Messages", nil, "trash", false, true)
	check("INBOX.Sent Items", nil, "sent", false, true)
	check("Junk Email", nil, "spam", false, true)
	check("Receipts", nil, "", false, false)
}
