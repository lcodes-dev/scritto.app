package core

import "testing"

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
