package core

import (
	"testing"
	"time"
)

func TestFindingIgnoresQuotedMail(t *testing.T) {
	reply := "Buongiorno,\nconfermo presa visione.\n\nIl 11 dic 2026, 09:25 +0100, Stefania <s@example.com> ha scritto:\n> in allegato la lettera"
	if HasEveryWord(beforeQuotedMail(reply), "lettera") {
		t.Error("a word only in the quote matched")
	}
	if !HasEveryWord(beforeQuotedMail(reply), "confer pres") {
		t.Error("words that start words of the reply didn't match")
	}
	if !HasEveryWord("La città è bella", "citta") {
		t.Error("accents should not matter")
	}
	if HasEveryWord("lettera", "ettera") {
		t.Error("a word should match only from its start")
	}
}

func TestConversationMessageMatchesTypedFilters(t *testing.T) {
	now := time.Date(2026, 12, 13, 12, 0, 0, 0, time.Local)
	message := ConversationMessage{SenderName: "Anna Ferri", SenderAddress: "anna@example.com", Recipients: "Lorenzo",
		Addresses: []string{"anna@example.com", "lorenzo@example.com"}, AttachmentNames: []string{"quote.pdf"},
		ReceivedAt: time.Date(2026, 12, 11, 9, 0, 0, 0, time.Local).Unix()}
	for _, tag := range []FilterTag{{Key: "from", Value: "anna"}, {Key: "to", Value: "lorenzo@"}, {Key: "has", Value: "attachment"},
		{Key: "is", Value: "read"}, {Key: "on", Value: "friday"}, {Key: "after", Value: "10 december"}, {Key: "before", Value: "today"}} {
		if !message.MatchesFilter(tag, now) {
			t.Errorf("%s:%s should match", tag.Key, tag.Value)
		}
	}
	for _, tag := range []FilterTag{{Key: "from", Value: "sara"}, {Key: "is", Value: "unread"}, {Key: "on", Value: "yesterday"}, {Key: "after", Value: "today"}} {
		if message.MatchesFilter(tag, now) {
			t.Errorf("%s:%s should not match", tag.Key, tag.Value)
		}
	}
}
