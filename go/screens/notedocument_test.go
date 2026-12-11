package screens

import (
	"encoding/json"
	"testing"
)

func TestNoteDocumentKeepsHeadingsListsChecklistsAndMarks(t *testing.T) {
	saved := `{"type":"doc","content":[` +
		`{"type":"heading","attrs":{"level":2},"content":[{"type":"text","text":"Agenda"}]},` +
		`{"type":"paragraph","content":[{"type":"text","text":"Launch "},{"type":"text","text":"date","marks":[{"type":"bold"},{"type":"highlight"}]}]},` +
		`{"type":"bulletList","content":[{"type":"listItem","content":[{"type":"paragraph","content":[{"type":"text","text":"One"}]},` +
		`{"type":"bulletList","content":[{"type":"listItem","content":[{"type":"paragraph","content":[{"type":"text","text":"Inside"}]}]}]}]}]},` +
		`{"type":"taskList","content":[{"type":"taskItem","attrs":{"checked":true},"content":[{"type":"paragraph","content":[{"type":"text","text":"Done"}]}]},` +
		`{"type":"taskItem","attrs":{"checked":false},"content":[{"type":"paragraph","content":[{"type":"text","text":"To do"}]}]}]}]}`
	var want, got any
	if err := json.Unmarshal([]byte(saved), &want); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(noteDocument(noteEditorText(saved))), &got); err != nil {
		t.Fatal(err)
	}
	wantText, _ := json.Marshal(want)
	gotText, _ := json.Marshal(got)
	if string(wantText) != string(gotText) {
		t.Fatalf("saved again as\n%s\nwant\n%s", gotText, wantText)
	}
}
