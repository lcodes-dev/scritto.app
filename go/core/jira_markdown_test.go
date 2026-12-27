package core

import (
	"strings"
	"testing"
)

func TestAJiraDocumentShowsAsMarkdown(t *testing.T) {
	document, err := decodeJSONKeepingNumbers(strings.NewReader(`{"type": "doc", "content": [
		{"type": "heading", "attrs": {"level": 2}, "content": [{"type": "text", "text": "Steps"}]},
		{"type": "paragraph", "content": [
			{"type": "text", "text": "Open "},
			{"type": "text", "text": "checkout", "marks": [{"type": "strong"}]},
			{"type": "text", "text": " and run "},
			{"type": "text", "text": "make_vat", "marks": [{"type": "code"}]},
			{"type": "hardBreak"},
			{"type": "text", "text": "see the docs", "marks": [{"type": "link", "attrs": {"href": "https://example.com/docs"}}]},
			{"type": "text", "text": " (2*3_4)"}]},
		{"type": "bulletList", "content": [
			{"type": "listItem", "content": [
				{"type": "paragraph", "content": [{"type": "text", "text": "Resellers"}]},
				{"type": "orderedList", "attrs": {"order": 3}, "content": [{"type": "listItem", "content": [{"type": "paragraph", "content": [{"type": "text", "text": "Italy"}]}]}]}]},
			{"type": "listItem", "content": [{"type": "paragraph", "content": [{"type": "text", "text": "Shops"}]}]}]},
		{"type": "codeBlock", "attrs": {"language": "go"}, "content": [{"type": "text", "text": "rate := 22"}]},
		{"type": "blockquote", "content": [{"type": "paragraph", "content": [{"type": "text", "text": "Quoted"}]}]}
	]}`))
	if err != nil {
		t.Fatal(err)
	}
	expectEqual(t, jiraMarkdown(document), "## Steps\n\n"+
		"Open **checkout** and run `make_vat`\\\n[see the docs](https://example.com/docs) (2\\*3\\_4)\n\n"+
		"- Resellers\n  3. Italy\n- Shops\n\n"+
		"```go\nrate := 22\n```\n\n"+
		"> Quoted")
}
