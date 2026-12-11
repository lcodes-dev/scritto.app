package core

import "testing"

func TestNamesAreSearchedFor(t *testing.T) {
	expectEqual(t, wordsToSearchFor("call Anna"), "Anna")
	expectEqual(t, wordsToSearchFor("Anna"), "Anna")
	expectEqual(t, wordsToSearchFor("call anna"), "call anna")
	expectEqual(t, wordsToSearchFor("c"), "")
}
