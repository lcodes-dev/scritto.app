package screens

import (
	"context"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"scritto/core"
)

func TestFindingInAConversationGreysOutWhatDoesNotMatch(t *testing.T) {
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
	inbox, err := scritto.ReadInboxScreen(core.InboxFilters{SearchText: "Website quote"}, 0, 1)
	if err != nil || len(inbox.Rows) == 0 {
		t.Fatal("no demo conversation", err)
	}
	store.showConversation(inbox.Rows[0].ConversationID)
	tt.Advance(300 * time.Millisecond)
	matching := func() int {
		count := 0
		for _, message := range shown().Messages {
			if matchesFilters(message) {
				count++
			}
		}
		return count
	}
	all := len(shown().Messages)
	if all < 2 || matching() != all {
		t.Fatalf("%d of %d match before finding", matching(), all)
	}
	tt.Key(ui.Cmd, ui.KeyF)
	tt.Type("Thanks")
	tt.Advance(300 * time.Millisecond)
	if found := matching(); found == 0 || found == all {
		t.Fatalf("finding a word in one email matched %d of %d", found, all)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Advance(300 * time.Millisecond)
	if matching() != all || store.conversationID.Peek() == "" {
		t.Fatal("Esc should clear the find and leave the conversation open")
	}
	tt.Key(ui.Cmd, ui.KeyF)
	tt.Type("has:attachment")
	tt.Key(0, ui.KeyEnter)
	tt.Advance(300 * time.Millisecond)
	if tags := conversationFind.Peek().tags; len(tags) != 1 || tags[0].Key != "has" {
		t.Fatalf("typing has:attachment should make a filter, not %v", tags)
	}
	if matching() != 0 {
		t.Fatal("no email here has an attachment, so none should match")
	}
}
