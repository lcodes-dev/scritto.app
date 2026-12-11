package core

import (
	"bytes"
	"testing"
)

func TestLinesStartingWithFromGetOneMoreQuote(t *testing.T) {
	var mbox bytes.Buffer
	writeMboxMessage(&mbox, "anna@example.com", 0, []byte("Subject: Hi\r\n\r\nFrom here on\r\n>From the start\r\nAll fine\r\n"))
	expectEqual(t, mbox.String(), "From anna@example.com Thu Jan  1 00:00:00 1970\nSubject: Hi\n\n>From here on\n>>From the start\nAll fine\n\n")
}

func TestAnMboxIsSplitAtItsFromLinesAndQuotedFromLinesAreRestored(t *testing.T) {
	mbox := []byte("From a@example.com Thu Dec  3 09:00:00 2026\nSubject: One\n\n>From the start\n>>From deeper\n\nFrom b@example.com Thu Dec  3 10:00:00 2026\nSubject: Two\n\nHi\n")
	messages := messagesInMbox(mbox)
	if len(messages) != 2 {
		t.Fatalf("%d messages", len(messages))
	}
	expectEqual(t, string(messages[0]), "Subject: One\n\nFrom the start\n>From deeper\n\n")
	expectEqual(t, string(messages[1]), "Subject: Two\n\nHi\n")
}
