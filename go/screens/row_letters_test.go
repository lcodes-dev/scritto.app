package screens

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"scritto/core"
)

func TestLettersActOnTheHoveredRowAndUndo(t *testing.T) {
	profile := t.TempDir()
	scritto, err := core.OpenScritto(profile)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := scritto.EnterLicence(ctx, testLicenceCode); err != nil {
		t.Fatal(err)
	}
	if err := scritto.AddDemoMailbox(50); err != nil {
		t.Fatal(err)
	}
	database, err := sql.Open("sqlite", filepath.Join(profile, "scritto.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	inMailbox := func(mailbox string) int {
		count := 0
		database.QueryRow("SELECT count(DISTINCT conversation_id) FROM messages WHERE mailbox = ?1", mailbox).Scan(&count)
		return count
	}
	tt := ui.NewTesterWith(AppView(ctx, scritto), 1280, 860, ui.TesterOptions{Now: time.Now()})
	defer tt.Close()
	tt.Frame()
	tt.Key(ui.Cmd, ui.Key2)
	tt.Advance(300 * time.Millisecond)

	inbox := inMailbox("inbox")
	tt.Key(0, ui.KeyE)
	if inMailbox("inbox") != inbox {
		t.Fatal("E with no row under the pointer archived something")
	}
	hoverRowAction(t, tt, "Done")
	tt.Key(0, ui.KeyE)
	tt.Advance(100 * time.Millisecond)
	if inMailbox("inbox") != inbox-1 {
		t.Fatal("E over a row didn't mark it done")
	}
	if !tt.HasText("Archived") {
		t.Fatal("no Undo toast after E")
	}
	tt.Key(ui.Cmd, ui.KeyZ)
	tt.Advance(100 * time.Millisecond)
	if inMailbox("inbox") != inbox {
		t.Fatal("Cmd+Z didn't bring the row back")
	}
	first := rowUnderPointer().ConversationID
	tt.Key(0, ui.KeyE)
	readInboxRowsAgain()
	tt.Advance(100 * time.Millisecond)
	if next := rowUnderPointer(); next == nil || next.ConversationID == first {
		t.Fatal("the next row didn't come under the pointer")
	}
	tt.Key(0, ui.KeyE)
	tt.Advance(100 * time.Millisecond)
	if inMailbox("inbox") != inbox-2 {
		t.Fatal("E twice with the pointer still didn't mark the two rows under it done")
	}
	tt.Key(ui.Cmd, ui.KeyZ)
	tt.Key(ui.Cmd, ui.KeyZ)
	tt.Advance(100 * time.Millisecond)
	if inMailbox("inbox") != inbox {
		t.Fatal("Cmd+Z twice didn't bring both rows back")
	}

	trash := inMailbox("trash")
	hoverRowAction(t, tt, "Delete")
	tt.Key(0, ui.KeyD)
	tt.Advance(100 * time.Millisecond)
	if inMailbox("trash") != trash+1 {
		t.Fatal("D over a row didn't delete it")
	}
	if err := tt.Click("Undo"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(100 * time.Millisecond)
	if inMailbox("trash") != trash {
		t.Fatal("Undo didn't bring the deleted row back")
	}

	hoverRowAction(t, tt, "Spam")
	tt.Key(0, ui.KeyS)
	tt.Advance(100 * time.Millisecond)
	if inMailbox("spam") != 1 {
		t.Fatal("S over a row didn't mark it as spam")
	}
	tt.Advance(6 * time.Second)
	if tt.HasText("Marked as spam") {
		t.Fatal("the toast stayed past 5 seconds")
	}
}

// hoverRowAction puts the pointer on the first mail row's action named name, lower than the page's header.
func hoverRowAction(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	for _, element := range tt.AccessAll() {
		if element.Name == name && element.Role == ui.RoleButton && element.Bounds.Y > 120 && element.Bounds.W > 0 {
			tt.MoveTo(element.Bounds.Center())
			return
		}
	}
	t.Fatalf("no row action %q", name)
}
