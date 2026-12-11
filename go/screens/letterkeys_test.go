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

func TestLetterShortcutsLeaveFieldsTheirLetters(t *testing.T) {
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
	drafts := func() int {
		count := 0
		database.QueryRow("SELECT count(*) FROM drafts").Scan(&count)
		return count
	}
	tt := ui.NewTesterWith(AppView(ctx, scritto), 1280, 860, ui.TesterOptions{Now: time.Now()})
	tt.Frame()
	tt.Key(0, ui.KeyC)
	if drafts() != 1 {
		t.Fatal("c with nothing focused didn't start an email")
	}
	tt.Key(ui.Cmd, ui.Key5)
	tt.Advance(300 * time.Millisecond)
	if err := tt.Click("Search notes"); err != nil {
		t.Fatal(err)
	}
	before := drafts()
	tt.Key(0, ui.KeyC)
	if drafts() != before {
		t.Fatal("c in a field started an email")
	}
	if err := tt.Click("Today"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyC)
	if drafts() != before+1 {
		t.Fatal("c outside a field didn't start an email")
	}
	tt.Key(ui.Cmd, ui.Key2)
	tt.Advance(300 * time.Millisecond)
	if err := tt.Click("People"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(300 * time.Millisecond)
	if !tt.Focused("Find a person") {
		t.Fatal("the people filter has no focus")
	}
	tt.Key(0, ui.KeyC)
	if drafts() != before+1 {
		t.Fatal("c in the people filter started an email")
	}
	tt.Close()
}
