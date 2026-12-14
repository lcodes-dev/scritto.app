package screens

import (
	"context"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"scritto/core"
)

const testLicenceCode = "dGVzdGVyQHNjcml0dG8uYXBw.gAmM9M5oQ8wab7nEChcrU4xOlyj9CtP2pS5pdQTO_IWxUhHKQsIGzwujVFz_VUcS07KNTxbDL6NKw2M_y-mnCA"

// TestTakeScreenshots draws the main screens to the folder SCRITTO_SCREENSHOTS names.
func TestTakeScreenshots(t *testing.T) {
	folder := os.Getenv("SCRITTO_SCREENSHOTS")
	if folder == "" {
		t.Skip("set SCRITTO_SCREENSHOTS to a folder to take screenshots")
	}
	if err := Setup(); err != nil {
		t.Fatal(err)
	}
	scritto, err := core.OpenScritto(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := scritto.EnterLicence(ctx, testLicenceCode); err != nil {
		t.Fatal(err)
	}
	if err := scritto.AddDemoMailbox(2000); err != nil {
		t.Fatal(err)
	}
	for _, dark := range []bool{false, true} {
		tt := ui.NewTesterWith(AppView(ctx, scritto), 1280, 860, ui.TesterOptions{Dark: dark, Now: time.Now()})
		tt.SetScale(2)
		tt.Frame()
		tt.Frame()
		look := "light"
		if dark {
			look = "dark"
		}
		save := func(name string) {
			tt.Advance(500 * time.Millisecond)
			file, err := os.Create(filepath.Join(folder, name+"-"+look+".png"))
			if err != nil {
				t.Fatal(err)
			}
			defer file.Close()
			if err := png.Encode(file, tt.Image()); err != nil {
				t.Fatal(err)
			}
		}
		save("01-today")
		if err := tt.Hover("Delete Call mum"); err != nil {
			t.Fatal(err)
		}
		save("01-today-row-actions")
		if err := tt.Click("Delete Call mum"); err != nil {
			t.Fatal(err)
		}
		tt.Advance(200 * time.Millisecond)
		save("01-today-deleted")
		if err := tt.Click("Undo"); err != nil {
			t.Fatal(err)
		}
		tt.MoveTo(ui.Point{})
		pages := []struct {
			key  ui.Key
			name string
		}{{ui.Key2, "02-inbox"}, {ui.Key3, "03-todo"}, {ui.Key4, "04-calendar"}, {ui.Key5, "05-notes"}, {ui.Key6, "06-later"}}
		for _, shown := range pages {
			tt.Key(ui.Cmd, shown.key)
			save(shown.name)
		}
		tt.Key(ui.Cmd, ui.Key3)
		tt.Frame()
		if err := tt.Hover("Delete Renew the domain"); err != nil {
			t.Fatal(err)
		}
		save("03-todo-row-actions")
		tt.MoveTo(ui.Point{})
		tt.Resize(1280, 1500)
		tt.Advance(200 * time.Millisecond)
		save("03-todo-imported")
		tt.Resize(1280, 860)
		tt.Key(ui.Cmd, ui.Key1)
		tt.Resize(1280, 2200)
		tt.Advance(200 * time.Millisecond)
		save("01-today-imported")
		tt.Resize(1280, 860)
		tt.Key(ui.Cmd, ui.Key3)
		openItem := func(title string) {
			if err := tt.Click(title); err != nil {
				t.Fatal(err)
			}
			for range 200 {
				tt.Advance(20 * time.Millisecond)
				if !tt.HasText("Reading it…") {
					break
				}
				time.Sleep(10 * time.Millisecond)
			}
		}
		tt.Resize(1280, 1500)
		openItem("Faster checkout on Safari")
		tt.Resize(1280, 1000)
		save("13-work-item-pull-request")
		if err := tt.Click("Merge"); err != nil {
			t.Fatal(err)
		}
		save("13-work-item-merge")
		tt.Key(0, ui.KeyEscape)
		tt.Key(0, ui.KeyEscape)
		tt.Resize(1280, 1500)
		openItem("Launch checklist for January")
		tt.Resize(1280, 1000)
		save("13-work-item-linear")
		tt.Key(0, ui.KeyEscape)
		tt.Resize(1280, 860)
		tt.Key(ui.Cmd, ui.Key2)
		tt.Frame()
		if err := tt.Hover("Sara Monti"); err != nil {
			t.Fatal(err)
		}
		save("02-inbox-row-actions")
		if err := tt.Click("Show done mail too"); err != nil {
			t.Fatal(err)
		}
		waitForTheInbox(tt)
		save("02-inbox-done")
		if err := tt.Click("Show done mail too"); err != nil {
			t.Fatal(err)
		}
		waitForTheInbox(tt)
		if err := tt.Click("Show spam instead"); err != nil {
			t.Fatal(err)
		}
		waitForTheInbox(tt)
		save("02-inbox-spam")
		if err := tt.Click("Show spam instead"); err != nil {
			t.Fatal(err)
		}
		waitForTheInbox(tt)
		if err := tt.Click("Filter"); err != nil {
			t.Fatal(err)
		}
		tt.Type("from:anna")
		tt.Advance(300 * time.Millisecond)
		save("02-inbox-typing-a-filter")
		tt.Key(0, ui.KeyEnter)
		tt.Type("1 dic")
		tt.Advance(300 * time.Millisecond)
		save("02-inbox-filtering-by-date")
		tt.Key(0, ui.KeyEnter)
		waitForTheInbox(tt)
		save("02-inbox-filtered")
		if err := tt.Click("Clear filters"); err != nil {
			t.Fatal(err)
		}
		for index, typed := range []string{"1 dicembre", "last week", "2017", "venerdì scorso", "after:il mese scorso", "before:3 giorni fa", "settimana s"} {
			if err := tt.Click("Filter"); err != nil {
				t.Fatal(err)
			}
			tt.Type(typed)
			tt.Advance(300 * time.Millisecond)
			save("06-date-" + itoa(index+1))
			for range []rune(typed) {
				tt.Key(0, ui.KeyBackspace)
			}
		}
		if err := tt.Click("Show unread only"); err != nil {
			t.Fatal(err)
		}
		waitForTheInbox(tt)
		save("02-inbox-unread-on")
		tt.Key(0, ui.KeyBackspace)
		waitForTheInbox(tt)
		if err := tt.Click("Sara Monti"); err != nil {
			t.Fatal(err)
		}
		save("09-conversation")
		if email, found := tt.Find("Email"); found {
			tt.Drag(ui.Point{X: email.X + 1, Y: email.Y + 12}, ui.Point{X: email.X + 330, Y: email.Y + 12})
			tt.Advance(100 * time.Millisecond)
			if err := tt.Click("Add"); err != nil {
				t.Fatal(err)
			}
			tt.Advance(100 * time.Millisecond)
			save("09-conversation-selection")
			if err := tt.Click("To-do, with a day"); err != nil {
				t.Fatal(err)
			}
			tt.Advance(100 * time.Millisecond)
			save("09-conversation-selection-todo")
			for _, text := range tt.Texts() {
				if strings.HasPrefix(text, "Tomorrow, ") {
					if err := tt.Click(text); err != nil {
						t.Fatal(err)
					}
					break
				}
			}
			tt.Advance(500 * time.Millisecond)
			save("09-conversation-linked-passage")
			tt.Key(ui.Cmd, ui.Key1)
			tt.Advance(300 * time.Millisecond)
			save("01-overview-after-linking")
			tt.Key(ui.Cmd, ui.Key2)
			tt.Advance(100 * time.Millisecond)
		}
		tt.Key(0, ui.KeyEscape)
		tt.Frame()
		for _, text := range tt.Texts() {
			if strings.HasPrefix(text, "Francesca, Me") || strings.HasPrefix(text, "Elena, Me") {
				if err := tt.Click(text); err != nil {
					t.Fatal(err)
				}
				break
			}
		}
		tt.Advance(300 * time.Millisecond)
		tt.Key(ui.Cmd, ui.KeyF)
		tt.Type("sounds")
		tt.Advance(300 * time.Millisecond)
		save("09-conversation-find")
		for range "sounds" {
			tt.Key(0, ui.KeyBackspace)
		}
		tt.Type("from:")
		tt.Advance(300 * time.Millisecond)
		save("09-conversation-find-typed-filter")
		tt.Key(0, ui.KeyEnter)
		tt.Advance(300 * time.Millisecond)
		save("09-conversation-find-filter-chip")
		tt.Key(0, ui.KeyEscape)
		tt.Key(0, ui.KeyEscape)
		tt.Key(ui.Cmd, ui.Key3)
		tt.Frame()
		if screen := todoScreen.Peek(); len(screen.Groups) > 0 {
			showTodo(screen.Groups[0].Rows[0].TodoID)
		}
		save("03-todo-open")
		today := time.Now().Format(time.DateOnly)
		longTitled, err := scritto.AddTodo(core.NewTodo{DueOn: &today, Typed: "Prenota qui: https://www.google.com/url?q=https://prenota.zerocoda.it/prenotazione/?zc_f%3DScelta%2B/%2BRevoca%26zc_l%3DViale%2BMonza&source=gmail&sa=E"})
		if err != nil {
			t.Fatal(err)
		}
		readTodoScreen()
		closeTodo()
		tt.Advance(200 * time.Millisecond)
		save("03-todo-long-title")
		showTodo(longTitled)
		save("03-todo-open-long-title")
		store.goToPage(newSendersPage)
		save("07-new-senders")
		store.goToPage(settingsPage)
		save("07-settings")
		store.goToPage(connectionsPage)
		tt.Frame()
		withSignIn := connectionsScreen.Peek()
		withSignIn.ServicesToAdd = append([]core.ServiceToAdd{}, withSignIn.ServicesToAdd...)
		for index := range withSignIn.ServicesToAdd {
			withSignIn.ServicesToAdd[index].CanSignIn = withSignIn.ServicesToAdd[index].Service != "jira"
		}
		connectionsScreen.Set(withSignIn)
		tt.Frame()
		save("07-settings-connections")
		store.goToPage(claudeCodeAndCodexPage)
		save("07-settings-claude-code")
		store.goToPage(rulesPage)
		save("07-settings-rules")
		store.goToPage(senderAddressesPage)
		save("07-settings-addresses")
		store.goToPage(addAccountPage)
		save("07-add-account")
		for _, provider := range []string{"Gmail", "iCloud"} {
			if err := tt.Click(provider); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			save("07-add-account-" + strings.ToLower(provider))
			if err := tt.Click("Back"); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
		}
		store.goToPage(senderAddressesPage)
		tt.Frame()
		opened := []struct {
			key   ui.Key
			click string
			name  string
		}{{ui.Key4, "Call with Kiko, 15:00–15:45, Google Meet", "04-calendar-event"}, {ui.Key5, "Call with Kiko", "05-notes-open"}}
		for _, shown := range opened {
			tt.Key(ui.Cmd, shown.key)
			tt.Frame()
			if err := tt.Click(shown.click); err != nil {
				t.Fatal(err)
			}
			save(shown.name)
		}
		tt.Key(0, ui.KeyEscape)
		dinner, err := scritto.ReadInboxScreen(core.InboxFilters{SearchText: "Dinner in Isola"}, 0, 1)
		if err != nil || len(dinner.Rows) == 0 {
			t.Fatal("no demo invitation", err)
		}
		store.showConversation(dinner.Rows[0].ConversationID)
		tt.Advance(300 * time.Millisecond)
		if _, offered := tt.Find("Add to calendar"); offered {
			save("02-meeting-offered")
			if err := tt.Click("Add to calendar"); err != nil {
				t.Fatal(err)
			}
			tt.Advance(300 * time.Millisecond)
		}
		save("02-meeting-added")
		if !tt.HasText("Open") {
			t.Fatal("adding the meeting shows no Open")
		}
		if err := tt.Click("Later"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		save("02-later-menu")
		tt.Type("tra 2 minuti")
		tt.Advance(100 * time.Millisecond)
		save("02-later-typed")
		tt.Key(0, ui.KeyEscape)
		tt.Key(0, ui.KeyEscape)
		tt.Key(0, ui.KeyEscape)
		tt.Key(ui.Cmd, ui.Key4)
		tt.Frame()
		offered := calendarScreen.Peek()
		offered.CalendarOffers = []core.CalendarOffer{{AccountID: "gmail-account", EmailAddress: "lorenzo@gmail.com", Provider: "gmail"}}
		calendarScreen.Set(offered)
		save("04-calendar-offer")
		teamsNotes := "________________________________________________\nRiunione di Microsoft Teams\nPartecipa a: https://teams.microsoft.com/meet/39246163394474?p=fnvcWafy\nID riunione: 392 461 633 944 74\nPasscode: aQ2fL2gz\n________________________________\nServe aiuto?<https://aka.ms/JoinTeamsMeeting?omkt=it-IT> | Riferimento di sistema<https://teams.microsoft.com/l/meetup-join/19%3ameeting>\nPer gli organizzatori: Opzioni riunione<https://teams.microsoft.com/meetingOptions/?organizerId=a9e6>\n[https://static.example.it/firma%20mail.jpg]\n________________________________________________\n[http://static.example.it/firma_2023.jpg] <https://www.example.it/uc/5xmille>"
		teamsAddress := "https://teams.microsoft.com/meet/39246163394474?p=fnvcWafy"
		shownEvent.Set(&core.EventDetail{EventID: "teams", Title: "Team DEV update", Colour: "#7cc4a4", DayLabel: "Tue 9 Jun", Starts: "10:00", Ends: "11:00",
			RepeatLabel: "Every week on Tue", Location: "Riunione Microsoft Teams", Notes: teamsNotes, TidyNotes: core.TidyEventNotes(teamsNotes),
			JoinAddress: &teamsAddress, MeetingService: "Microsoft Teams"})
		save("04-calendar-teams")
		shownEvent.Set(nil)
		tt.Key(ui.Cmd, ui.Key1)
		tt.Key(ui.Cmd, ui.KeyK)
		save("08-palette")
		tt.Type("call Anna tomorrow 10")
		tt.Advance(300 * time.Millisecond)
		save("08-palette-capture")
		tt.Key(0, ui.KeyEscape)
		tt.Close()
	}
	draftID, err := scritto.StartDraft(core.NewDraft{Type: "new"})
	if err != nil {
		t.Fatal(err)
	}
	composer := ui.NewTesterWith(func() {
		themedWindow(func() s.Color { return colors.card }, func() { composerView(draftID) })
	}, 680, 620, ui.TesterOptions{Now: time.Now()})
	composer.SetScale(2)
	composer.Frame()
	composer.Advance(500 * time.Millisecond)
	file, err := os.Create(filepath.Join(folder, "10-composer-light.png"))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if err := png.Encode(file, composer.Image()); err != nil {
		t.Fatal(err)
	}
	composer.DragFiles(ui.Point{X: 340, Y: 400})
	composer.Frame()
	dragged, err := os.Create(filepath.Join(folder, "10-composer-dragging-light.png"))
	if err != nil {
		t.Fatal(err)
	}
	defer dragged.Close()
	if err := png.Encode(dragged, composer.Image()); err != nil {
		t.Fatal(err)
	}
	composer.Close()
}

// waitForTheInbox waits until the list read in the background for new filters shows.
func waitForTheInbox(tt *ui.Tester) {
	for started := time.Now(); isReadingInbox.Peek() && time.Since(started) < 5*time.Second; {
		time.Sleep(10 * time.Millisecond)
		tt.Frame()
	}
}
