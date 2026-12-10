package core

import "testing"

func TestTypedWordsBecomePrefixSearches(t *testing.T) {
	expectEqual(t, *fullTextSearchQuery("  ann quot "), `"ann"* "quot"*`)
	expectEqual(t, *fullTextSearchQuery(`say "hi"`), `"say"* "hi"*`)
	expectEqual(t, fullTextSearchQuery("   ") == nil, true)
}
