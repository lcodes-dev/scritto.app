package screens

import (
	"context"
	"reflect"
	"time"

	"github.com/egoist/mygo/ui"

	"scritto/core"
)

type page string

const (
	todayPage              page = "today"
	newSendersPage         page = "newSenders"
	inboxPage              page = "inbox"
	laterPage              page = "later"
	todoPage               page = "todo"
	calendarPage           page = "calendar"
	notesPage              page = "notes"
	connectionsPage        page = "connections"
	claudeCodeAndCodexPage page = "claudeCodeAndCodex"
	addAccountPage         page = "addAccount"
	senderAddressesPage    page = "senderAddresses"
	rulesPage              page = "rules"
	blockedSendersPage     page = "blockedSenders"
	settingsPage           page = "settings"
	licencePage            page = "licence"
	archivedAccountPage    page = "archivedAccount"
)

const inboxRowsPerRead = 100

// appStore keeps the screens the app last read from the core, and reads the ones on
// display again whenever the core says something changed.
type appStore struct {
	scritto *core.Scritto
	ctx     context.Context

	licence          *ui.Signal[core.LicenceScreen]
	hasAccounts      *ui.Signal[bool]
	page             *ui.Signal[page]
	filters          *ui.Signal[core.InboxFilters]
	archivedAccount  *ui.Signal[*string]
	sidebar          *ui.Signal[core.SidebarScreen]
	today            *ui.Signal[core.TodayScreen]
	settings         *ui.Signal[core.SettingsScreen]
	confirmation     *ui.Signal[*core.ActionResult]
	paletteIsOpen    *ui.Signal[bool]
	conversationID   *ui.Signal[string]
	placesBefore     *ui.Signal[[]placeChange]
	shownTodoID      *ui.Signal[string]
	shownEventID     *ui.Signal[string]
	shownNoteID      *ui.Signal[string]
	conversationName *ui.Signal[string]
}

var store *appStore

type place struct {
	page           page
	conversationID string
	todoID         string
	eventID        string
	noteID         string
	name           string
}

type placeChange struct {
	before place
	opened place
}

func newStore(scritto *core.Scritto) *appStore {
	made := &appStore{scritto: scritto}
	licence, _ := scritto.ReadLicenceScreen()
	hasAccounts, _ := scritto.HasAccounts()
	settings, _ := scritto.ReadSettingsScreen()
	made.licence = screenSignal(licence)
	made.hasAccounts = ui.NewSignal(hasAccounts)
	made.page = ui.NewSignal(todayPage)
	made.filters = screenSignal(core.InboxFilters{})
	made.archivedAccount = ui.NewSignal[*string](nil)
	made.sidebar = screenSignal(core.SidebarScreen{})
	made.today = screenSignal(core.TodayScreen{})
	made.settings = screenSignal(settings)
	made.confirmation = ui.NewSignal[*core.ActionResult](nil)
	made.paletteIsOpen = ui.NewSignal(false)
	made.conversationID = ui.NewSignal("")
	made.conversationName = ui.NewSignal("")
	made.placesBefore = screenSignal[[]placeChange](nil)
	made.shownTodoID = ui.NewSignal("")
	made.shownEventID = ui.NewSignal("")
	made.shownNoteID = ui.NewSignal("")
	return made
}

// keepScreensUpToDate reads the screens on display again after a change: one read at a time, then
// a rest four times as long as the read took, so a burst of changes from sync becomes one read.
// The licence is read every hour so the trial counts down while Scritto stays open.
func (store *appStore) keepScreensUpToDate(ctx context.Context) {
	c := ui.Current()
	c.Post(store.readScreensOnDisplay)
	go func() {
		seen := store.scritto.LatestChangeNumber()
		for ctx.Err() == nil {
			seen = store.scritto.WaitUntilSomethingChanges(ctx, seen)
			store.showDueNotifications()
			store.openDraftsWrittenByAIApps(c)
			readTook := make(chan time.Duration, 1)
			c.Post(func() {
				started := time.Now()
				store.readScreensOnDisplay()
				readTook <- time.Since(started)
			})
			select {
			case took := <-readTook:
				restFor(ctx, 4*took)
			case <-ctx.Done():
			}
		}
	}()
	go func() {
		ticker := time.NewTicker(time.Hour)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				c.Post(store.readLicence)
			}
		}
	}()
}

func restFor(ctx context.Context, duration time.Duration) {
	timer := time.NewTimer(duration)
	defer timer.Stop()
	select {
	case <-timer.C:
	case <-ctx.Done():
	}
}

func (store *appStore) openDraftsWrittenByAIApps(c *ui.Context) {
	for _, draftID := range store.scritto.TakeDraftsToShow() {
		c.Post(func() { openComposer(draftID) })
	}
}

func (store *appStore) readLicence() {
	if licence, err := store.scritto.ReadLicenceScreen(); err == nil {
		store.licence.Set(licence)
	}
}

func (store *appStore) readScreensOnDisplay() {
	if sidebar, err := store.scritto.ReadSidebarScreen(); err == nil {
		store.sidebar.Set(sidebar)
	}
	shown := store.page.Peek()
	if shown == todayPage || shown == newSendersPage {
		if today, err := store.scritto.ReadTodayScreen(); err == nil {
			store.today.Set(today)
		}
	}
	if shown == settingsPage || shown == blockedSendersPage {
		if settings, err := store.scritto.ReadSettingsScreen(); err == nil {
			store.settings.Set(settings)
		}
	}
	for _, refresh := range pageRefreshers {
		refresh(shown)
	}
}

// pageRefreshers read the screens of pages kept in their own files again.
var pageRefreshers []func(shown page)

func (store *appStore) goToPage(target page) {
	store.closeConversation()
	if target == inboxPage {
		filters := store.filters.Peek()
		filters.Bundle = nil
		store.filters.Set(filters)
	}
	store.page.Set(target)
	store.readScreensOnDisplay()
}

func (store *appStore) showInboxOf(accountID *string) {
	filters := store.filters.Peek()
	filters.AccountID = accountID
	store.filters.Set(filters)
	store.goToPage(inboxPage)
}

func (store *appStore) showArchivedAccount(accountID string) {
	store.archivedAccount.Set(&accountID)
	store.goToPage(archivedAccountPage)
}

func (store *appStore) showAllMail(accountID *string) {
	store.archivedAccount.Set(accountID)
	store.goToPage(archivedAccountPage)
}

func (store *appStore) closeConversation() {
	store.conversationID.Set("")
	store.conversationName.Set("")
}

// perform is the one way to change anything.
func (store *appStore) perform(action core.UserAction) core.ActionResult {
	result, err := store.scritto.PerformUserAction(action)
	if err != nil {
		store.showConfirmation(err.Error())
		return result
	}
	if result.Confirmation != "" {
		store.confirmation.Set(&result)
	}
	return result
}

func (store *appStore) performAndClose(action core.UserAction) {
	store.perform(action)
	store.closeConversation()
}

func (store *appStore) showConfirmation(text string) {
	store.confirmation.Set(&core.ActionResult{Confirmation: text})
}

func (store *appStore) dismissConfirmation() {
	store.confirmation.Set(nil)
}

func (store *appStore) checkForNewMail() {
	if err := store.scritto.CheckForNewMail(); err != nil {
		store.showConfirmation(err.Error())
		return
	}
	store.showConfirmation("Checking for new mail…")
}

func (store *appStore) pauseSyncing(accountID string, paused bool) {
	if err := store.scritto.PauseSyncing(accountID, paused); err != nil {
		store.showConfirmation(err.Error())
		return
	}
	if paused {
		store.showConfirmation("Syncing paused")
	} else {
		store.showConfirmation("Syncing again")
	}
}

func (store *appStore) openCommandPalette()  { store.paletteIsOpen.Set(true) }
func (store *appStore) closeCommandPalette() { store.paletteIsOpen.Set(false) }

var pageNames = map[page]string{
	todayPage: "Today", inboxPage: "Inbox", todoPage: "To-do", calendarPage: "Calendar",
	notesPage: "Notes", laterPage: "Later", newSendersPage: "New senders",
}

func shortened(name string) string {
	runes := []rune(name)
	if len(runes) > 40 {
		return string(runes[:39]) + "…"
	}
	return name
}

// itemNames give the name of what a page shows open, for the back arrow.
var itemNames []func(shown page) string

func (store *appStore) currentPlace() place {
	shown := store.page.Get()
	current := place{page: shown, conversationID: store.conversationID.Get()}
	if shown == todoPage {
		current.todoID = store.shownTodoID.Get()
	}
	if shown == calendarPage {
		current.eventID = store.shownEventID.Get()
	}
	if shown == notesPage {
		current.noteID = store.shownNoteID.Get()
	}
	name := store.conversationName.Get()
	for _, itemName := range itemNames {
		if name == "" {
			name = itemName(shown)
		}
	}
	if name == "" {
		name = pageNames[shown]
	}
	if name == "" {
		name = "the last page"
	}
	current.name = shortened(name)
	return current
}

// openLinked opens something linked to what is shown, remembering where to come back to.
func (store *appStore) openLinked(open func()) {
	before := store.currentPlace()
	open()
	store.placesBefore.Set(append(append([]placeChange{}, store.placesBefore.Peek()...), placeChange{before: before, opened: store.currentPlace()}))
}

func samePlace(one place, other place) bool {
	return one.page == other.page && one.conversationID == other.conversationID && one.todoID == other.todoID &&
		one.eventID == other.eventID && one.noteID == other.noteID
}

// previousPlace is where the back arrow goes, while the linked item is still what shows.
func (store *appStore) previousPlace() *place {
	changes := store.placesBefore.Get()
	if len(changes) == 0 {
		return nil
	}
	last := changes[len(changes)-1]
	if !samePlace(last.opened, store.currentPlace()) {
		return nil
	}
	return &last.before
}

// placeOpeners open a to-do, event or note again, from the pages that show them.
var placeOpeners []func(target place)

func (store *appStore) goBackToPreviousPlace() {
	previous := store.previousPlace()
	if previous == nil {
		return
	}
	changes := store.placesBefore.Peek()
	store.placesBefore.Set(changes[:len(changes)-1])
	store.goToPage(previous.page)
	for _, open := range placeOpeners {
		open(*previous)
	}
	if previous.conversationID != "" {
		store.showConversation(previous.conversationID)
	}
}

// showConversation is set by the conversation page.
func (store *appStore) showConversation(conversationID string) {
	if conversationOpener != nil {
		conversationOpener(conversationID)
	}
}

var conversationOpener func(conversationID string)

// screenSignal holds a screen read from the core, and tells only when it changed.
func screenSignal[T any](value T) *ui.Signal[T] {
	return ui.NewSignalFunc(value, func(one T, other T) bool { return reflect.DeepEqual(one, other) })
}
