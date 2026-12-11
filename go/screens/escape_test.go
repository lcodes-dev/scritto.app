package screens

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"scritto/core"
)

func TestEscapeClosesWhatIsOnTopOnePressAtATime(t *testing.T) {
	scritto, err := core.OpenScritto(t.TempDir())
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
	tt := ui.NewTesterWith(AppView(ctx, scritto), 1280, 860, ui.TesterOptions{Now: time.Now()})
	tt.Frame()

	tt.Key(ui.Cmd, ui.Key4)
	tt.Advance(300 * time.Millisecond)
	if err := tt.Click("Event"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(300 * time.Millisecond)
	if store.shownEventID.Peek() == "" {
		t.Fatal("the new event didn't open")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Advance(300 * time.Millisecond)
	if store.shownEventID.Peek() != "" {
		t.Fatal("Esc didn't close the event")
	}

	inbox, err := scritto.ReadInboxScreen(core.InboxFilters{}, 0, 1)
	if err != nil || len(inbox.Rows) == 0 {
		t.Fatal("no demo mail", err)
	}
	store.showConversation(inbox.Rows[0].ConversationID)
	tt.Advance(300 * time.Millisecond)
	replyBox := ""
	for _, text := range tt.Texts() {
		if strings.HasPrefix(text, "Reply to ") || text == "Write a reply…" {
			replyBox = text
		}
	}
	if err := tt.Click(replyBox); err != nil {
		t.Fatal(err)
	}
	tt.Advance(300 * time.Millisecond)
	isWriting := func() bool {
		for _, box := range openedBoxes {
			if box.isOpen() {
				return true
			}
		}
		return false
	}
	if !isWriting() {
		t.Fatal("Reply didn't open the reply box")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Advance(300 * time.Millisecond)
	if isWriting() || store.conversationID.Peek() == "" {
		t.Fatal("the first Esc should fold the reply box and leave the conversation open")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Advance(300 * time.Millisecond)
	if store.conversationID.Peek() != "" {
		t.Fatal("the second Esc should close the conversation")
	}
}
