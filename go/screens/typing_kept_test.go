package screens

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"scritto/core"
)

// Saving a note or a to-do changes its row in the list; what is typed after that must stay.
func TestTypingInANoteOrATodoKeepsWhatIsTypedAfterItSaves(t *testing.T) {
	scritto, err := core.OpenScritto(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := scritto.EnterLicence(ctx, testLicenceCode); err != nil {
		t.Fatal(err)
	}
	if err := scritto.AddDemoMailbox(20); err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTesterWith(AppView(ctx, scritto), 1280, 860, ui.TesterOptions{Now: time.Now()})
	tt.Frame()

	noteID := startNote(nil, "")
	tt.Advance(300 * time.Millisecond)
	if err := tt.Click("Note text"); err != nil {
		t.Fatal(err)
	}
	tt.Type("Plans for Monday")
	tt.Advance(100 * time.Millisecond)
	tt.Advance(2 * time.Second)
	tt.Type(" and Tuesday")
	tt.Advance(2 * time.Second)
	note, err := scritto.ReadNoteDetail(noteID)
	if err != nil || note == nil || !strings.Contains(note.Document, "Plans for Monday and Tuesday") {
		t.Fatalf("the note lost what was typed after it saved: %+v", note)
	}

	todoID, err := scritto.AddTodo(core.NewTodo{Typed: "Call the bank"})
	if err != nil {
		t.Fatal(err)
	}
	showTodo(todoID)
	tt.Advance(300 * time.Millisecond)
	if err := tt.Focus("To-do notes"); err != nil {
		t.Fatal(err)
	}
	tt.Type("Ask about")
	tt.Advance(2 * time.Second)
	tt.Type(" the card")
	tt.Advance(2 * time.Second)
	todo, err := scritto.ReadTodoDetail(todoID)
	if err := tt.Focus("Title"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyEnd)
	tt.Type(" today")
	tt.Advance(2 * time.Second)
	tt.Type(" please")
	tt.Advance(2 * time.Second)
	todo, err = scritto.ReadTodoDetail(todoID)
	if err != nil || todo == nil || todo.Notes != "Ask about the card" || todo.Title != "Call the bank today please" {
		t.Fatalf("the to-do lost what was typed after it saved: %+v", todo)
	}
}
