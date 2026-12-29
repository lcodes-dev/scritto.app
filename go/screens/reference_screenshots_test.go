package screens

import (
	"context"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"scritto/core"
)

// TestTakeReferenceScreenshots saves every page, menu, dialog and state it can reach with demo mail, light
// and dark, in one folder for each area of the app, under the folder SCRITTO_REFERENCE names. A step that
// can't be done is an error that names its picture; the other pictures are still taken.
func TestTakeReferenceScreenshots(t *testing.T) {
	folder := os.Getenv("SCRITTO_REFERENCE")
	if folder == "" {
		t.Skip("set SCRITTO_REFERENCE to a folder to take the reference screenshots")
	}
	if err := Setup(); err != nil {
		t.Fatal(err)
	}
	areas := []struct {
		name  string
		start string
		take  func(camera *referenceCamera)
	}{
		{"01-start", "unlicensed", photographLicence},
		{"01-start", "no account", photographWelcome},
		{"02-overview", "demo", photographOverview},
		{"02-overview", "tidied demo", photographOverviewWhenDone},
		{"03-inbox", "demo", photographInbox},
		{"04-conversation", "demo", photographConversation},
		{"05-composer", "demo", photographComposer},
		{"06-todo", "demo", photographTodo},
		{"07-work-items", "demo", photographWorkItems},
		{"08-calendar", "demo", photographCalendar},
		{"09-notes", "demo", photographNotes},
		{"10-new-senders", "demo", photographNewSenders},
		{"11-settings", "demo", photographSettings},
		{"12-palette", "demo", photographPalette},
		{"13-themes", "demo", photographThemes},
		{"14-window-sizes", "demo", photographWindowSizes},
	}
	for _, area := range areas {
		for _, look := range []string{"light", "dark"} {
			if look == "dark" && area.name == "14-window-sizes" {
				continue
			}
			t.Run(area.name+" "+area.start+" "+look, func(t *testing.T) {
				camera := newReferenceCamera(t, filepath.Join(folder, area.name), area.start, look)
				area.take(camera)
			})
		}
	}
}

type referenceCamera struct {
	*ui.Tester
	t       *testing.T
	folder  string
	look    string
	scritto *core.Scritto
	window  *ui.Context
	// isStaged: a picture shows made-up values, which reading the screens again would take away.
	isStaged bool
	// typed is what was typed last, whose suggestions the Blood port's demo data needs.
	typed string
}

func newReferenceCamera(t *testing.T, folder string, start string, look string) *referenceCamera {
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	scritto, err := core.OpenScritto(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	now := pretendTime(t, scritto)
	ctx, cancel := context.WithCancel(context.Background())
	if start != "unlicensed" {
		if err := scritto.EnterLicence(ctx, testLicenceCode); err != nil {
			t.Fatal(err)
		}
	}
	if strings.HasSuffix(start, "demo") {
		if err := scritto.AddDemoMailbox(2000); err != nil {
			t.Fatal(err)
		}
	}
	camera := &referenceCamera{t: t, folder: folder, look: look, scritto: scritto}
	app := AppView(ctx, scritto)
	tester := ui.NewTesterWith(func() {
		camera.window = ui.Current()
		app()
	}, 1280, 860, ui.TesterOptions{Dark: look == "dark", Now: now})
	tester.SetScale(2)
	camera.Tester = tester
	t.Cleanup(func() {
		tester.Close()
		cancel()
	})
	camera.settle()
	return camera
}

// do runs change in the window, as a press there would.
func (camera *referenceCamera) do(change func()) {
	camera.window.Post(change)
	camera.settle()
}

// stage shows made-up values, for states demo mail can't reach.
func (camera *referenceCamera) stage(change func()) {
	camera.isStaged = true
	camera.do(change)
}

// write puts the caret in the field named label and types.
func (camera *referenceCamera) write(tester *ui.Tester, label string, typed string) {
	camera.t.Helper()
	field, found := tester.AccessByRole(ui.RoleTextField, label)
	if !found {
		camera.t.Errorf("no field %q", label)
		return
	}
	tester.ClickAt(ui.Point{X: field.Bounds.X + 12, Y: field.Bounds.Y + min(14, field.Bounds.H/2)})
	tester.Frame()
	tester.Type(typed)
	tester.Frame()
}

// Type types text where the caret is.
func (camera *referenceCamera) Type(text string) {
	camera.typed = text
	camera.Tester.Type(text)
}

// settle gives work done away from the window time to come back, and movements time to end.
func (camera *referenceCamera) settle() {
	for range 6 {
		time.Sleep(15 * time.Millisecond)
		camera.Advance(100 * time.Millisecond)
	}
}

func (camera *referenceCamera) save(name string) {
	camera.settle()
	camera.saveOf(camera.Tester, name)
	camera.saveDemoData(name)
}

func (camera *referenceCamera) saveOf(tester *ui.Tester, name string) {
	file, err := os.Create(filepath.Join(camera.folder, name+"-"+camera.look+".png"))
	if err != nil {
		camera.t.Fatal(err)
	}
	defer file.Close()
	if err := png.Encode(file, tester.Image()); err != nil {
		camera.t.Fatal(err)
	}
}

func (camera *referenceCamera) try(err error) {
	camera.t.Helper()
	if err != nil {
		problem, _, _ := strings.Cut(err.Error(), " among [")
		camera.t.Error(problem)
	}
}

func (camera *referenceCamera) click(labels ...string) {
	camera.t.Helper()
	for _, label := range labels {
		camera.try(camera.Click(wholeLabel(camera.Tester, label)))
		camera.Advance(150 * time.Millisecond)
	}
	camera.settle()
	camera.readAgain()
}

// readAgain reads the screens as the app does after a change, without waiting for it to.
func (camera *referenceCamera) readAgain() {
	if !camera.isStaged {
		camera.do(func() { store.readScreensOnDisplay() })
	}
}

// wholeLabel is the shown label that is start, or else the first that begins with it.
func wholeLabel(tester *ui.Tester, start string) string {
	shown := tester.Texts()
	if slices.Contains(shown, start) {
		return start
	}
	for _, label := range shown {
		if strings.HasPrefix(label, start) {
			return label
		}
	}
	return start
}

// saveAfter clicks each label in turn, then takes the picture with the pointer away from the window.
func (camera *referenceCamera) saveAfter(name string, labels ...string) {
	camera.t.Helper()
	camera.click(labels...)
	camera.save(name)
}

func (camera *referenceCamera) escape() {
	camera.Key(0, ui.KeyEscape)
	camera.settle()
}

// saveTall takes a picture of a window tall enough for the whole page.
func (camera *referenceCamera) saveTall(name string, height float32) {
	camera.Resize(1280, height)
	camera.save(name)
	camera.Resize(1280, 860)
	camera.settle()
}

func (camera *referenceCamera) page(target page) {
	camera.typed = ""
	camera.isStaged = false
	camera.do(func() {
		store.dismissConfirmation()
		store.closeConversation()
		store.goToPage(target)
	})
	camera.MoveTo(ui.Point{})
	camera.settle()
}

func (camera *referenceCamera) openEmailAbout(searchText string) string {
	camera.t.Helper()
	found, err := camera.scritto.ReadInboxScreen(core.InboxFilters{SearchText: searchText, ShowsDone: true}, 0, 1)
	if err != nil || len(found.Rows) == 0 {
		camera.t.Errorf("no email about %q: %v", searchText, err)
		return ""
	}
	camera.do(func() {
		store.dismissConfirmation()
		store.showConversation(found.Rows[0].ConversationID)
	})
	camera.MoveTo(ui.Point{})
	camera.settle()
	return found.Rows[0].ConversationID
}

func photographLicence(camera *referenceCamera) {
	camera.save("licence-first-start")
	camera.write(camera.Tester, "Licence key", "wrong.code")
	camera.saveAfter("licence-wrong-key", "Use this key")
	ended := store.licence.Peek()
	ended.HasTrialEnded = true
	camera.stage(func() { store.licence.Set(ended) })
	camera.save("licence-trial-ended-staged")
}

func photographWelcome(camera *referenceCamera) {
	camera.save("welcome-add-your-mail")
	for _, form := range []struct{ provider, name string }{
		{"Gmail", "gmail"}, {"Outlook", "outlook"}, {"iCloud", "icloud"}, {"Fastmail", "fastmail"},
		{"Proton Mail", "proton"}, {"Other mail account", "other"},
	} {
		camera.saveAfter("welcome-"+form.name, form.provider)
		if form.name == "other" {
			camera.saveAfter("welcome-other-missing-address", "Continue")
			camera.saveAfter("welcome-other-set-up-manually", "Set up manually")
		}
		camera.click("Back")
	}
	camera.saveAfter("welcome-thunderbird-not-found", "Mail from Thunderbird")
}

func photographOverview(camera *referenceCamera) {
	camera.save("overview")
	camera.saveTall("overview-whole-page", 2600)
	camera.try(camera.Hover(wholeLabel(camera.Tester, "Call mum")))
	camera.save("overview-row-actions")
	camera.saveAfter("overview-deleted-undo", "Delete Call mum")
	camera.click("Undo")
	camera.page(todayPage)
	camera.try(camera.Hover(wholeLabel(camera.Tester, "Pay the gym membership")))
	camera.save("overview-row-actions-todoist")
	camera.try(camera.Hover(wholeLabel(camera.Tester, "Anna Ferri")))
	camera.save("overview-row-actions-email")
	camera.try(camera.Hover(wholeLabel(camera.Tester, "PayPal")))
	camera.save("overview-row-actions-new-sender")
	camera.MoveTo(ui.Point{})

	trial := store.licence.Peek()
	days := 5
	trial.TrialDaysLeft = &days
	camera.stage(func() { store.licence.Set(trial) })
	camera.save("overview-during-trial-staged")
	camera.do(func() { store.goToPage(licencePage) })
	camera.save("licence-during-trial-staged")

	camera.page(todayPage)
	today := store.today.Peek()
	today.NotSent = []core.NotSentEmail{{DraftID: "none", Subject: "Offer for the spring campaign", SendProblem: "Not sent: the server didn't accept the address marco@"}}
	today.SignedOut = []core.SignedOutConnection{{Name: "GitHub", Problem: "The sign-in ended. Connect it again."}}
	camera.stage(func() { store.today.Set(today) })
	camera.saveTall("overview-problems-staged", 1100)
}

func photographOverviewWhenDone(camera *referenceCamera) {
	camera.do(func() {
		store.today.Set(core.TodayScreen{DateTitle: store.today.Peek().DateTitle, Greeting: store.today.Peek().Greeting, Summary: "Nothing needs you right now"})
	})
	camera.save("overview-all-done-staged")
}

func photographInbox(camera *referenceCamera) {
	camera.page(inboxPage)
	camera.save("inbox")
	camera.try(camera.Hover(wholeLabel(camera.Tester, "Sara Monti")))
	camera.save("inbox-row-actions")
	camera.Key(0, ui.KeyE)
	camera.readAgain()
	camera.save("inbox-done-undo")
	camera.click("Undo")
	camera.page(inboxPage)
	camera.Scroll(ui.Point{X: 700, Y: 600}, 0, 900)
	camera.save("inbox-scrolled")
	camera.page(todayPage)
	camera.page(inboxPage)
	camera.saveAfter("inbox-filters-menu", "Filters you can use")
	camera.escape()
	camera.page(inboxPage)
	camera.saveAfter("inbox-unread-only", "Show unread only")
	camera.click("Show unread only")
	camera.saveAfter("inbox-with-done-mail", "Show done mail too")
	camera.click("Show done mail too")
	camera.saveAfter("spam-empty", "Show spam instead")
	camera.click("Show spam instead")
	for _, typed := range []struct{ text, name string }{
		{"from:anna", "person"}, {"1 dic", "date-italian"}, {"last week", "date-week"}, {"2017", "date-year"}, {"before:3 giorni fa", "date-before"},
	} {
		camera.click("Filter")
		camera.Type(typed.text)
		camera.save("inbox-filter-typing-" + typed.name)
		for range []rune(typed.text) {
			camera.Key(0, ui.KeyBackspace)
		}
		camera.settle()
	}
	camera.click("Filter")
	camera.Type("from:anna")
	camera.settle()
	camera.Key(0, ui.KeyEnter)
	camera.settle()
	camera.save("inbox-filtered-by-person")
	camera.Type("from:nobody-at-all")
	camera.settle()
	camera.Key(0, ui.KeyEnter)
	camera.Type("zzzz")
	camera.save("inbox-nothing-matches")
	camera.Key(0, ui.KeyEscape)
	// What is still in the field would search again a moment later.
	for range "zzzz" {
		camera.Key(0, ui.KeyBackspace)
	}
	camera.do(func() { clearFilters() })
	camera.settle()

	newsletters, notifications := "newsletters", "notifications"
	camera.do(func() { showBundle(&newsletters) })
	camera.save("bundle-newsletters")
	camera.do(func() { showBundle(&notifications) })
	camera.save("bundle-notifications")
	camera.saveAfter("bundle-all-read", "Mark all read")
	camera.do(func() { showBundle(nil) })
	camera.do(func() { store.dismissConfirmation() })
	account := store.sidebar.Peek().Accounts[1].AccountID
	camera.do(func() { store.showInboxOf(&account) })
	camera.save("inbox-of-one-account")
	camera.do(func() { store.showInboxOf(nil) })
	camera.do(func() { store.showAllMail(nil) })
	camera.save("all-mail")

	camera.page(laterPage)
	camera.save("later-empty")
	conversationID := camera.openEmailAbout("Saturday climbing")
	choices := camera.scritto.ReadLaterChoices("tomorrow")
	if len(choices) == 0 {
		camera.t.Error("no Later choice")
	} else {
		camera.do(func() { store.putConversationOff(conversationID, choices[0]) })
	}
	camera.save("inbox-put-off-undo")
	camera.page(laterPage)
	camera.save("later")
	camera.do(func() { store.showConversation(conversationID) })
	camera.save("later-conversation-bring-back")
	camera.page(inboxPage)
	spam, err := camera.scritto.ReadInboxScreen(core.InboxFilters{SearchText: "Flights to Lisbon"}, 0, 1)
	camera.try(err)
	camera.do(func() {
		store.perform(core.UserAction{Type: "moveConversationToSpam", ConversationID: spam.Rows[0].ConversationID})
	})
	camera.saveAfter("spam", "Show spam instead")
	camera.click("Show spam instead")

	camera.try(camera.scritto.ArchiveAccount(account))
	camera.settle()
	camera.do(func() { store.showArchivedAccount(account) })
	camera.save("archived-account")
	camera.page(settingsPage)
	camera.saveAfter("archived-account-settings-menu", "More for hello@studio.example")
}

func photographConversation(camera *referenceCamera) {
	camera.page(inboxPage)
	camera.saveAfter("conversation", "Sara Monti")
	camera.saveAfter("conversation-more-menu", "More")
	camera.escape()
	camera.saveAfter("conversation-later-menu", "Later")
	camera.Type("tra 2 minuti")
	camera.save("conversation-later-typed")
	camera.escape()
	camera.saveAfter("conversation-add-menu", "Add")
	camera.saveAfter("conversation-add-todo", "To-do, with a day")
	camera.escape()
	camera.saveAfter("conversation-add-event", "Add", "Event, in the calendar")
	camera.escape()
	camera.saveAfter("conversation-add-reminder", "Add", "Reminder, at a time")
	camera.escape()
	camera.saveAfter("conversation-link-an-issue", "Add", "Link an issue")
	camera.escape()

	camera.openEmailAbout("Quick question about the B2B area")
	if email, found := camera.Find("Email"); found {
		camera.Drag(ui.Point{X: email.X + 1, Y: email.Y + 12}, ui.Point{X: email.X + 330, Y: email.Y + 12})
		camera.settle()
		camera.saveAfter("conversation-text-selected-add", "Add")
		camera.click("To-do, with a day")
		camera.click("Tomorrow, ")
		camera.save("conversation-linked-passage")
	}

	camera.openEmailAbout("Website quote, phase 2")
	camera.save("conversation-thread")
	camera.saveAfter("conversation-thread-all-open", "Open all")
	camera.Key(ui.Cmd, ui.KeyF)
	camera.Type("price")
	camera.save("conversation-find")
	for range "price" {
		camera.Key(0, ui.KeyBackspace)
	}
	camera.Type("from:")
	camera.save("conversation-find-person")
	camera.Key(0, ui.KeyEnter)
	camera.save("conversation-find-person-chosen")
	camera.escape()
	camera.escape()

	camera.openEmailAbout("Dinner in Isola")
	camera.save("conversation-invitation")
	camera.saveAfter("conversation-invitation-accepted", "Accept")
	camera.do(store.dismissConfirmation)
	camera.saveAfter("conversation-invitation-declined", "Decline")

	camera.openEmailAbout("Your account is on hold")
	camera.save("conversation-phishing-warning")
	camera.openEmailAbout("What's new in December")
	camera.save("conversation-newsletter")
	camera.saveAfter("conversation-move-sender", "Move this sender")
	camera.escape()
	camera.openEmailAbout("Issue 112")
	camera.save("conversation-remote-images-as-text")
	camera.saveAfter("conversation-sender-details", "The Weekly Desk")

	found, err := camera.scritto.ReadInboxScreen(core.InboxFilters{SearchText: "Plans for January"}, 0, 50)
	camera.try(err)
	for _, row := range found.Rows {
		if row.HasAttachments {
			camera.do(func() { store.showConversation(row.ConversationID) })
			break
		}
	}
	camera.save("conversation-attachment")

	camera.openEmailAbout("Saturday climbing")
	camera.saveAfter("reply-box-open", "Reply to "+openConversation.Peek().ShownMessage.SenderName+"…")
	camera.Type("Sounds great, see you at 8:30!")
	camera.save("reply-box-written")
	camera.saveAfter("reply-box-reminder-menu", followUpShortLabel(0))
	camera.escape()
	camera.saveAfter("reply-box-sending", "Send")
	camera.openEmailAbout("Payout on its way")
	camera.saveAfter("reply-draft-needs-ai-app", "Draft reply")
	suggestedTo := *openConversation.Peek()
	suggestedTo.SuggestedReply = &core.SuggestedReply{DraftID: "none", Text: "Thanks, I'll check it on Monday.", SuggestedBy: "Claude Code"}
	camera.do(func() { store.dismissConfirmation() })
	camera.stage(func() { openConversation.Set(&suggestedTo) })
	camera.saveAfter("reply-draft-from-claude-code-staged", "Reply to "+suggestedTo.ShownMessage.SenderName+"…")
	failed := *openConversation.Peek()
	failed.SuggestedReply = nil
	failed.Outgoing = []core.OutgoingReply{
		{DraftID: "one", Recipients: "Marco Bassi", Preview: "Thanks, all clear.", TimeLabel: "11:40"},
		{DraftID: "two", Recipients: "Marco Bassi", Preview: "One more thing about the payout.", TimeLabel: "11:42", Problem: "The server didn't accept the address."},
	}
	camera.stage(func() { openConversation.Set(&failed) })
	camera.save("reply-sending-and-not-sent-staged")
}

// photographComposer draws the composer's window on its own.
func photographComposer(camera *referenceCamera) {
	take := func(newDraft core.NewDraft, width float32, height float32, use func(composer *ui.Tester, save func(name string))) {
		draftID, err := camera.scritto.StartDraft(newDraft)
		if err != nil {
			camera.t.Error(err)
			return
		}
		composer := ui.NewTesterWith(func() {
			themedWindow(func() s.Color { return colors.card }, func() { composerView(draftID) })
		}, width, height, ui.TesterOptions{Dark: camera.look == "dark", Now: time.Now()})
		defer composer.Close()
		composer.SetScale(2)
		use(composer, func(name string) {
			composer.Advance(600 * time.Millisecond)
			camera.saveOf(composer, name)
			camera.saveDraftDemo(name, draftID)
		})
	}
	take(core.NewDraft{Type: "new"}, 680, 620, func(composer *ui.Tester, save func(string)) {
		composer.Frame()
		save("composer-new")
		camera.try(composer.Click(wholeLabel(composer, "From ")))
		save("composer-from-menu")
		composer.Key(0, ui.KeyEscape)
		camera.try(composer.Click("Cc Bcc"))
		save("composer-cc-bcc")
		camera.write(composer, "To", "Anna Ferri <anna@kiko.example>")
		camera.write(composer, "Subject", "Launch in January")
		camera.write(composer, "Message", "Hi Anna, January works for us.")
		save("composer-written")
		camera.try(composer.Click("No reminder"))
		save("composer-reminder-menu")
		composer.Key(0, ui.KeyEscape)
		composer.DragFiles(ui.Point{X: 340, Y: 400})
		save("composer-dragging-a-file")
		attachment := filepath.Join(camera.t.TempDir(), "price-list.csv")
		camera.try(os.WriteFile(attachment, []byte("sku,price\n1,20\n"), 0o644))
		composer.DropFiles(ui.Point{X: 340, Y: 400}, attachment)
		save("composer-attachment")
	})
	take(core.NewDraft{Type: "new"}, 680, 620, func(composer *ui.Tester, save func(string)) {
		composer.Frame()
		camera.write(composer, "To", "marco at example")
		camera.try(composer.Click("Send"))
		save("composer-wrong-address")
	})
	found, err := camera.scritto.ReadInboxScreen(core.InboxFilters{SearchText: "Website quote, phase 2"}, 0, 1)
	camera.try(err)
	conversation, err := camera.scritto.ReadConversationScreen(found.Rows[0].ConversationID, nil)
	camera.try(err)
	messageID := conversation.ShownMessage.MessageID
	take(core.NewDraft{Type: "reply", MessageID: messageID}, 680, 620, func(composer *ui.Tester, save func(string)) {
		composer.Frame()
		save("composer-reply")
		camera.try(composer.Click("•••"))
		save("composer-reply-quote-open")
	})
	take(core.NewDraft{Type: "forward", MessageID: messageID}, 680, 620, func(composer *ui.Tester, save func(string)) {
		composer.Frame()
		save("composer-forward")
	})
}

func photographTodo(camera *referenceCamera) {
	camera.page(todoPage)
	camera.save("todo")
	camera.saveTall("todo-whole-page", 1700)
	camera.try(camera.Hover(wholeLabel(camera.Tester, "Renew the domain")))
	camera.save("todo-row-actions")
	camera.MoveTo(ui.Point{})
	camera.click("Add a to-do")
	camera.Type("Call Anna tomorrow 10 #Studio")
	camera.save("todo-typing-a-new-one")
	camera.Key(0, ui.KeyEnter)
	camera.save("todo-added")
	camera.saveAfter("todo-one-list", "Studio, ")
	camera.do(func() { closeTodo() })
	camera.do(func() { chooseTodoList(nil) })
	camera.saveAfter("todo-lists-menu", "List")
	camera.escape()

	open := func(title string) {
		camera.t.Helper()
		camera.do(func() { closeTodo() })
		for _, group := range todoScreen.Peek().Groups {
			for _, row := range group.Rows {
				if row.Title == title {
					camera.do(func() { showTodo(row.TodoID) })
					camera.settle()
					return
				}
			}
		}
		camera.t.Errorf("no to-do %q", title)
	}
	open("Send the Q3 report")
	camera.save("todo-open")
	camera.saveAfter("todo-open-day-menu", shownTodo.Peek().DueLabel)
	camera.escape()
	open("Send the Q3 report")
	if dayChip, found := camera.Find(shownTodo.Peek().DueLabel); found {
		camera.ClickAt(ui.Point{X: dayChip.X + dayChip.W + 40, Y: dayChip.Y + dayChip.H/2})
	}
	camera.save("todo-open-list-menu")
	camera.escape()
	open("Answer Anna about the launch date")
	camera.save("todo-open-from-email")
	camera.saveTall("todo-open-from-email-whole", 1200)
	open("Pay the gym membership")
	camera.save("todo-open-todoist")
	camera.do(func() { closeTodo() })
	for _, group := range todoScreen.Peek().Groups {
		for _, row := range group.Rows {
			if row.Title == "Answer Anna about the launch date" {
				camera.do(func() { markTodo(row.TodoID, true) })
			}
		}
	}
	camera.save("todo-done-offers-reply")
	camera.do(func() { store.dismissConfirmation() })
	camera.click("Show done to-dos")
	camera.saveTall("todo-with-done", 1700)

	waiting := todoScreen.Peek()
	waiting.Waiting = []core.NoReplyYet{{ConversationID: "none", MessageID: "none", Subject: "Website quote, phase 2", Recipients: "Anna Ferri", TimeLabel: "3 days ago"}}
	camera.stage(func() { todoScreen.Set(waiting) })
	camera.saveTall("todo-waiting-for-a-reply-staged", 1900)
	camera.stage(func() { todoScreen.Set(core.TodoScreen{}) })
	camera.save("todo-empty-staged")
}

func photographWorkItems(camera *referenceCamera) {
	camera.page(todoPage)
	open := func(title string) {
		camera.t.Helper()
		camera.do(func() { closeWorkItem() })
		for _, group := range todoScreen.Peek().Groups {
			for _, row := range group.Rows {
				if row.Title == title {
					camera.do(func() { showWorkItem(row.TodoID) })
					for range 60 {
						camera.settle()
						if !camera.HasText("Reading it…") {
							return
						}
					}
				}
			}
		}
		camera.t.Errorf("no item %q", title)
	}
	open("Faster checkout on Safari")
	camera.save("github-pull-request")
	camera.saveAfter("github-merge", "Merge")
	camera.escape()
	open("Safari: payment page stays blank")
	camera.save("github-issue-without-comments")
	open("Import B2B price lists from CSV")
	camera.click("Comment on ")
	camera.Type("I'll take this one.")
	camera.save("github-issue-writing-a-comment")
	open("Launch checklist for January")
	camera.save("linear-issue")
}

func photographCalendar(camera *referenceCamera) {
	camera.page(calendarPage)
	camera.save("calendar-week")
	camera.saveTall("calendar-week-tall-window", 1500)
	camera.saveAfter("calendar-calendars-menu", "Calendars")
	camera.saveAfter("calendar-add-a-calendar", "Add a calendar")
	for _, form := range []struct{ choice, name string }{
		{"Google Calendar", "google"}, {"iCloud, ", "icloud"}, {"Fastmail, ", "fastmail"}, {"Other CalDAV", "other-caldav"}, {"On this computer, ", "on-this-computer"},
	} {
		camera.saveAfter("calendar-add-"+form.name, form.choice)
		camera.click("Back")
	}
	camera.click("Done")
	open := func(title string) {
		camera.do(func() {
			for _, day := range calendarScreen.Peek().Days {
				for _, event := range day.TimedEvents {
					if event.Title == title {
						showEvent(event.EventID)
						return
					}
				}
			}
			camera.t.Errorf("no event %q", title)
		})
	}
	open("Call with Kiko")
	camera.save("calendar-event")
	camera.saveAfter("calendar-event-calendar-menu", shownEvent.Peek().CalendarName)
	camera.escape()
	open("Call with Kiko")
	camera.saveAfter("calendar-event-alert-menu", "10 minutes before")
	camera.escape()
	open("Call with Kiko")
	if chip, found := camera.Find("All day"); found {
		camera.ClickAt(ui.Point{X: chip.X, Y: chip.Y - 24})
	}
	camera.save("calendar-event-day-menu")
	camera.escape()
	open("Gym")
	camera.save("calendar-repeating-event")
	camera.do(func() { closeEvent() })
	camera.saveAfter("calendar-new-event", "Event")
	camera.do(func() { closeEvent() })
	camera.settle()
	camera.Press(ui.Point{X: 1150, Y: 330}, 0)
	camera.MoveTo(ui.Point{X: 1150, Y: 420})
	camera.save("calendar-dragging-a-new-event")
	camera.Release(ui.Point{X: 1150, Y: 420})
	camera.settle()
	camera.do(func() { closeEvent() })
	camera.page(calendarPage)
	camera.saveAfter("calendar-month", "Month view")
	camera.saveAfter("calendar-next-month", "Next")
	camera.click("Week view", "Today")

	offered := calendarScreen.Peek()
	offered.CalendarOffers = []core.CalendarOffer{{AccountID: "gmail-account", EmailAddress: "lorenzo@example.com", Provider: "gmail"}}
	camera.stage(func() { calendarScreen.Set(offered) })
	camera.save("calendar-offer-from-account-staged")
	camera.do(func() { readCalendarScreen() })
	for _, day := range calendarScreen.Peek().Days {
		for _, event := range day.TimedEvents {
			if event.Title == "Call with Kiko" {
				camera.do(func() { join(event) })
			}
		}
	}
	camera.save("calendar-take-notes-for-the-call")
}

func photographNotes(camera *referenceCamera) {
	camera.page(notesPage)
	camera.save("notes")
	camera.saveAfter("note-open", "Call with Kiko")
	camera.do(func() { closeNote() })
	camera.settle()
	camera.click("Filter notes")
	camera.Type("lisbon")
	camera.save("notes-filtered")
	for range "lisbon" {
		camera.Key(0, ui.KeyBackspace)
	}
	camera.Type("zzzz")
	camera.save("notes-nothing-found")
	for range "zzzz" {
		camera.Key(0, ui.KeyBackspace)
	}
	camera.settle()
	camera.saveAfter("note-new", "New note")
	camera.do(func() { closeNote() })
	camera.stage(func() { notesScreen.Set(core.NotesScreen{}) })
	camera.save("notes-empty-staged")
}

func photographNewSenders(camera *referenceCamera) {
	camera.page(newSendersPage)
	camera.save("new-senders")
	camera.saveAfter("new-senders-blocked-undo", "Block")
	camera.do(store.dismissConfirmation)
	camera.saveAfter("new-senders-allowed-undo", "Allow")
	for len(newSendersInOrder()) > 0 {
		before := len(newSendersInOrder())
		camera.do(func() { allowFirstNewSender() })
		camera.readAgain()
		camera.settle()
		if len(newSendersInOrder()) >= before {
			camera.t.Error("a new sender stays after Allow")
			break
		}
	}
	camera.do(func() { store.dismissConfirmation() })
	camera.save("new-senders-none-left")
	camera.page(blockedSendersPage)
	camera.save("blocked-senders")
	camera.saveAfter("blocked-senders-none", "Unblock")
}

func photographSettings(camera *referenceCamera) {
	camera.page(settingsPage)
	camera.save("settings")
	camera.saveTall("settings-whole-page", 2000)
	camera.saveAfter("settings-account-menu", "More for lorenzo@example.com")
	camera.saveAfter("settings-archive-account", "Archive this account…")
	camera.click("Cancel")
	camera.saveAfter("settings-remove-account", "More for lorenzo@example.com", "Remove this account…")
	camera.click("Cancel")
	sidebar := store.sidebar.Peek()
	healthy := sidebar.Accounts
	sidebar.Accounts = append([]core.SidebarAccount{}, healthy...)
	sidebar.Accounts[0].HasSyncProblem, sidebar.Accounts[0].SignIn, sidebar.Accounts[0].SyncStatus = true, "password", "Can't sign in: the password was refused"
	sidebar.Accounts[1].SignIn, sidebar.Accounts[1].IsPaused, sidebar.Accounts[1].SyncStatus = "browser", true, "Paused"
	camera.stage(func() { store.sidebar.Set(sidebar) })
	camera.save("settings-account-problem-and-paused-staged")
	camera.saveAfter("settings-sign-in-again-staged", "Sign in again")
	camera.click("Cancel")
	sidebar.Accounts = healthy
	camera.stage(func() { store.sidebar.Set(sidebar) })

	camera.page(addAccountPage)
	camera.save("add-account")
	camera.page(senderAddressesPage)
	camera.save("sender-addresses")
	camera.page(rulesPage)
	camera.save("rules-none")
	camera.saveAfter("rules-field-menu", "sender")
	camera.escape()
	_, err := camera.scritto.AddRule(core.NewRule{Field: "sender", Contains: "figma.com", Action: "archive"})
	camera.try(err)
	camera.page(settingsPage)
	camera.page(rulesPage)
	camera.save("rules")
	camera.page(blockedSendersPage)
	camera.save("blocked-senders-empty")

	camera.page(connectionsPage)
	camera.save("connections")
	camera.saveAfter("connections-menu", "More for GitHub")
	camera.escape()
	camera.saveAfter("connections-add-jira", "Connect Jira")
	camera.click("Cancel")
	ended := connectionsScreen.Peek()
	ended.Connected = append([]core.ConnectionRow{}, ended.Connected...)
	ended.Connected[0].IsDemo, ended.Connected[0].NeedsReconnecting, ended.Connected[0].CanSignIn, ended.Connected[0].SyncProblem =
		false, true, true, "The sign-in ended. Connect it again."
	camera.stage(func() { connectionsScreen.Set(ended) })
	camera.save("connections-needs-reconnecting-staged")

	camera.page(claudeCodeAndCodexPage)
	camera.save("claude-code-off")
	camera.saveTall("claude-code-off-whole-page", 1300)
	camera.saveAfter("claude-code-setup-command", "Setup command for Claude Code")
	on := aiAppsScreen.Peek()
	on.IsOn, on.OnSinceLabel = true, "on since 09:12"
	on.Apps = append([]core.AiAppRow{}, on.Apps...)
	on.Apps[0].Detail = "Last used 11:26 · 3 actions today"
	conversationID := "none"
	on.Activity = []core.ActivityGroup{{Title: "Today", Rows: []core.ActivityRow{
		{ActivityID: "1", Summary: "Drafted a reply to Anna Ferri", Detail: "Claude Code · 11:26 · Re: Website quote, phase 2", MadeKind: "draft", MadeID: "1", ConversationID: &conversationID, StillExists: true},
		{ActivityID: "2", Summary: "Added the to-do “Send the revised timeline”", Detail: "Claude Code · 11:20", MadeKind: "todo", MadeID: "2", StillExists: true},
		{ActivityID: "3", Summary: "Wrote the note “January launch”", Detail: "Claude Code · 11:02 · undone by you", MadeKind: "note", MadeID: "3", IsUndone: true},
	}}}
	camera.stage(func() { aiAppsScreen.Set(on) })
	camera.saveTall("claude-code-on-with-activity-staged", 1400)
}

func photographPalette(camera *referenceCamera) {
	camera.Key(ui.Cmd, ui.KeyK)
	camera.save("palette")
	for _, typed := range []struct{ text, name string }{
		{"call Anna tomorrow 10", "capture-todo"}, {"lunch with Marco friday 13-14", "capture-event"}, {"invoice", "search"}, {"settings", "go-to"},
	} {
		camera.Type(typed.text)
		camera.save("palette-" + typed.name)
		for range []rune(typed.text) {
			camera.Key(0, ui.KeyBackspace)
		}
		camera.settle()
	}
	camera.escape()
	camera.page(inboxPage)
	camera.click("Sara Monti")
	camera.Key(ui.Cmd, ui.KeyK)
	camera.save("palette-in-a-conversation")
}

func photographThemes(camera *referenceCamera) {
	for _, theme := range themes {
		if theme.ID == "night" && camera.look == "light" {
			continue // Night is always dark.
		}
		camera.do(func() { chooseLook(theme.ID, camera.look) })
		camera.page(todayPage)
		camera.save(theme.ID + "-overview")
		camera.page(inboxPage)
		camera.save(theme.ID + "-inbox")
		camera.openEmailAbout("Website quote, phase 2")
		camera.save(theme.ID + "-conversation")
	}
}

func photographWindowSizes(camera *referenceCamera) {
	for _, size := range []struct {
		name          string
		width, height float32
	}{{"wide-1680", 1680, 1000}, {"medium-900", 900, 760}, {"narrow-560", 560, 760}, {"smallest-480", 480, 480}} {
		camera.Resize(size.width, size.height)
		for _, shown := range []struct {
			page page
			name string
		}{{todayPage, "overview"}, {inboxPage, "inbox"}, {todoPage, "todo"}, {calendarPage, "calendar"}, {notesPage, "notes"}, {settingsPage, "settings"}} {
			camera.page(shown.page)
			camera.save(size.name + "-" + shown.name)
		}
		camera.openEmailAbout("Website quote, phase 2")
		camera.save(size.name + "-conversation")
		camera.do(func() { store.closeConversation() })
	}
}
