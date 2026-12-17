package screens

import (
	"context"
	"slices"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"scritto/core"
)

// secondsToastShows is how long "Archived · Undo" stays at the bottom of the window.
const secondsToastShows = 5

// Setup registers the fonts; call it once before the first window.
func Setup() error {
	return registerFonts()
}

// AppView is the window: the sidebar with the pages and accounts, the page itself, and an
// open conversation on top. Before a licence it asks for one, and without any account it
// shows the welcome page.
func AppView(ctx context.Context, scritto *core.Scritto) func() {
	return func() {
		store = newStore(scritto)
		inboxScreen = screenSignal(core.InboxScreen{})
		isReadingInbox = ui.NewSignal(false)
		inboxReadNumber = 0
		resetConversationState()
		resetTodoState()
		resetWorkItemState()
		resetCalendarState()
		resetNotesState()
		sendersDecided = screenSignal(0)
		newSenderToShowFirst = screenSignal("")
		resetSettingsState()
		store.ctx = ctx
		store.keepScreensUpToDate(ctx)
		bindKeys()
		forgetScrollsWhenThePageChanges()
		themedWindow(colorsBackground, func() {
			showChosenAppIcon()
			withLetterKeys(appContent)
		})
		ui.Current().Post(openWhatWaitedUntilTheAppShowed)
	}
}

func colorsBackground() s.Color { return colors.background }

// themedWindow draws a window's content in the chosen theme and appearance, again as they change.
func themedWindow(background func() s.Color, content func()) {
	ui.DynamicOn(func() string { return store.settings.Get().Theme }, func(themeID string) {
		useTheme(themeID)
		ui.Effect(func() {
			chosen := store.settings.Get()
			showLook(chosen.Theme, chosen.Appearance)
		})
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(background()), s.Font(sansFont),
			s.FontSize(bodyFontSize), s.TextColor(colors.foreground)).Children(content)
	})
}

func appContent() {
	ui.Show(func() bool { return store.licence.Get().IsLicensed }, func() {
		ui.Show(store.hasAccounts.Get, mailApp, func() {
			ui.Column().Style(s.Grow(1)).Children(func() {
				windowTitleBar()
				addAccountView(true)
			})
		})
	}, func() {
		ui.Column().Style(s.Grow(1)).Children(func() {
			windowTitleBar()
			licenceView()
		})
	})
}

// windowTitleBar is the room the window's buttons take, which drags the window.
func windowTitleBar() {
	bar := ui.Current().TitleBar()
	ui.Box().DragWindow().Style(s.NoShrink(true), s.Dynamic(func() s.Attr { return s.Height(max(bar.Get().Height, 28)) }))
}

func mailApp() {
	ui.Row().Style(s.Grow(1), s.Align(s.Stretch)).Children(func() {
		sidebarView()
		ui.Column().Style(s.Grow(1), s.MinWidth(0)).Selectable().Children(func() {
			currentPage()
			ui.Show(func() bool { return shownWorkItemTodoID.Get() != "" }, workItemView)
			ui.Show(func() bool { return store.conversationID.Get() != "" }, conversationView)
			confirmationToast()
			commandPalette()
		})
	})
}

// pageParts is what the window knows about a page: its name, how to draw it, how to read it
// again after a change, the name of the to-do, event or note it shows open (for the back
// arrow), and how to open one of those again.
type pageParts struct {
	name         string
	view         func()
	readAgain    func()
	openItemName func() string
	openAgain    func(target place)
}

func partsOf(shown page) pageParts {
	switch shown {
	case todayPage:
		return pageParts{name: "Overview", view: todayView, readAgain: readToday}
	case newSendersPage:
		return pageParts{name: "New senders", view: newSendersView, readAgain: readToday}
	case inboxPage:
		return pageParts{name: "Inbox", view: inboxView, readAgain: readInboxRowsAgain}
	case laterPage:
		return pageParts{name: "Later", view: inboxView, readAgain: readInboxRowsAgain}
	case archivedAccountPage:
		return pageParts{view: inboxView, readAgain: readInboxRowsAgain}
	case todoPage:
		return pageParts{name: "To-do", view: todoView, readAgain: readTodoPageAgain,
			openItemName: func() string {
				return titleOf(shownTodo.Get(), func(todo core.TodoDetail) string { return todo.Title })
			},
			openAgain: func(target place) {
				if target.todoID != "" {
					showTodo(target.todoID)
				}
			}}
	case calendarPage:
		return pageParts{name: "Calendar", view: calendarView, readAgain: readCalendarScreen,
			openItemName: func() string {
				return titleOf(shownEvent.Get(), func(event core.EventDetail) string { return event.Title })
			},
			openAgain: func(target place) {
				if target.eventID != "" {
					showEvent(target.eventID)
				}
			}}
	case notesPage:
		return pageParts{name: "Notes", view: notesView, readAgain: readNotesPageAgain,
			openItemName: func() string {
				return titleOf(shownNote.Get(), func(note core.NoteDetail) string { return note.Title })
			},
			openAgain: func(target place) {
				if target.noteID != "" {
					showNote(target.noteID)
				}
			}}
	case settingsPage:
		return pageParts{view: settingsView, readAgain: func() { readSettings(); readConnectionsAndAiApps() }}
	case connectionsPage:
		return pageParts{view: connectionsView, readAgain: readConnectionsAndAiApps}
	case claudeCodeAndCodexPage:
		return pageParts{view: aiAppsView, readAgain: readConnectionsAndAiApps}
	case blockedSendersPage:
		return pageParts{view: blockedSendersView, readAgain: readSettings}
	case rulesPage:
		return pageParts{name: "Rules", view: rulesView}
	case senderAddressesPage:
		return pageParts{view: senderAddressesView}
	case addAccountPage:
		return pageParts{view: func() { addAccountView(false) }}
	}
	return pageParts{}
}

func titleOf[Item any](shown *Item, title func(Item) string) string {
	if shown == nil {
		return ""
	}
	return title(*shown)
}

func readToday() {
	if today, err := store.scritto.ReadTodayScreen(); err == nil {
		store.today.Set(today)
	}
}

// currentPage draws the page shown; Later and an archived account are the Inbox's view, kept
// as it is when switching between them.
func currentPage() {
	ui.DynamicOn(func() page {
		shown := store.page.Get()
		if shown == laterPage || shown == archivedAccountPage {
			return inboxPage
		}
		return shown
	}, func(shown page) {
		parts := partsOf(shown)
		if parts.view != nil {
			parts.view()
			return
		}
		ui.Column().Style(s.Grow(1)).Children(func() {
			pageHeader(parts.name, nil, nil)
		})
	})
}

// confirmationToast is "Archived · Undo" at the bottom of the window, for a few seconds after a change.
// A to-do made from an email, once done, offers to reply to that email.
func confirmationToast() {
	ui.Effect(func() {
		if store.confirmation.Get() == nil {
			return
		}
		cancel := ui.Current().After(secondsToastShows*time.Second, store.dismissConfirmation)
		ui.OnCleanup(cancel)
	})
	ui.Show(func() bool { return store.confirmation.Get() != nil }, func() {
		shown := store.confirmation.Peek()
		ui.Row().PassThrough(true).Style(s.Position(s.Absolute), s.Bottom(20), s.Left(0), s.Right(0), s.Justify(s.Center)).Children(func() {
			ui.Row().Role(ui.RoleAlert).PassThrough(false).Style(s.Gap(12), s.Radius(10), s.Background(colors.toast), s.Padding(8, 16),
				s.Shadow(s.BoxShadow{Y: 10, Blur: 15, Spread: -3, Color: s.RGBA(0, 0, 0, 0.1)})).Children(func() {
				if shown.Service != "" {
					serviceBadge(shown.Service, 16)
				}
				ui.Text(shown.Confirmation).Style(textStyle(13, colors.toastForeground))
				if shown.CanBeUndone {
					toastAction("Undo", func() {
						store.dismissConfirmation()
						undoLastAction()
					})
				}
				if shown.ReplyToMessageID != "" {
					messageID := shown.ReplyToMessageID
					toastAction("Reply", func() {
						store.dismissConfirmation()
						writeEmail(core.NewDraft{Type: "reply", MessageID: messageID})
					})
				}
			})
		})
	})
}

func toastAction(label string, onPress func()) {
	ui.ButtonBase().Label(label).OnClick(onPress).Style(s.Radius(6), s.Padding(2, 6), s.Pressed(s.Opacity(0.6))).Children(func() {
		ui.Text(label).Style(textStyle(13, colors.toastForeground), s.FontWeight(s.Semibold), s.Underline(true))
	})
}

func bindKeys() {
	ui.Shortcut(ui.Cmd, ui.Key1, func() { store.goToPage(todayPage) })
	ui.Shortcut(ui.Cmd, ui.Key2, func() { store.showInboxOf(nil) })
	ui.Shortcut(ui.Cmd, ui.Key3, func() { store.goToPage(todoPage) })
	ui.Shortcut(ui.Cmd, ui.Key4, func() { store.goToPage(calendarPage) })
	ui.Shortcut(ui.Cmd, ui.Key5, func() { store.goToPage(notesPage) })
	ui.Shortcut(ui.Cmd, ui.Key6, func() { store.goToPage(laterPage) })
	ui.Shortcut(ui.Cmd, ui.KeyK, store.openCommandPalette)
	ui.Shortcut(0, ui.KeyEscape, store.goBack)
	ui.Shortcut(ui.Cmd, ui.KeyZ, undoLastAction)
	ui.Shortcut(ui.Cmd, ui.KeyN, func() { writeEmail(core.NewDraft{Type: "new"}) })
	ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyN, store.checkForNewMail)
	ui.Shortcut(ui.Cmd, ui.KeyR, store.checkForNewMailHere)
	ui.Shortcut(ui.Cmd, ui.KeyF, focusConversationFind)
}

// letterKeys are the shortcuts of a letter alone: c, e, u, r, a, b, f, s and d. E, S and D act on the
// mail row under the pointer first.
func letterKeys() map[ui.Key]func() {
	shown := func() string { return store.conversationID.Peek() }
	return map[ui.Key]func(){
		ui.KeyC: func() { writeEmail(core.NewDraft{Type: "new"}) },
		ui.KeyS: func() { performOnHoveredRow(ui.KeyS) },
		ui.KeyD: func() { performOnHoveredRow(ui.KeyD) },
		ui.KeyE: func() {
			if performOnHoveredRow(ui.KeyE) {
				return
			}
			if conversation := shownConversation(); conversation != nil && conversation.IsInInbox {
				store.performAndClose(core.UserAction{Type: "archiveConversation", ConversationID: conversation.ConversationID})
			}
		},
		ui.KeyU: func() {
			if id := shown(); id != "" {
				store.performAndClose(core.UserAction{Type: "markConversationAsUnread", ConversationID: id})
			}
		},
		ui.KeyR: func() {
			if conversation := shownConversation(); conversation != nil {
				writeEmail(core.NewDraft{Type: "reply", MessageID: conversation.ShownMessage.MessageID})
			}
		},
		ui.KeyA: func() {
			if conversation := shownConversation(); conversation != nil {
				writeEmail(core.NewDraft{Type: "reply", MessageID: conversation.ShownMessage.MessageID, ToEveryone: true})
			} else if store.page.Peek() == newSendersPage {
				allowFirstNewSender()
			}
		},
		ui.KeyB: func() {
			if shown() == "" && store.page.Peek() == newSendersPage {
				blockFirstNewSender()
			}
		},
		ui.KeyF: func() {
			if conversation := shownConversation(); conversation != nil {
				writeEmail(core.NewDraft{Type: "forward", MessageID: conversation.ShownMessage.MessageID})
			}
		},
	}
}

// withLetterKeys gives the letter shortcuts their keys, except while a field or an editor has the focus,
// which types them: inside the window the content takes them before shortcuts would, and window
// shortcuts take them only while nothing has the focus, in the window or in a popover.
func withLetterKeys(content func()) {
	keys := letterKeys()
	var window ui.Element
	ui.Column().Ref(&window).Style(s.Grow(1), s.Width(s.Fill)).OnKey(func(key ui.KeyEvent) bool {
		run, isLetter := keys[key.Key]
		if !isLetter || key.Mods != 0 || ui.Current().FocusTakesText() {
			return false
		}
		run()
		return true
	}).Children(func() {
		content()
		ui.Show(func() bool {
			if window.FocusWithin() {
				return false
			}
			popoversChanged.Get()
			for _, popover := range openPopovers {
				if popover.FocusWithin() {
					return false
				}
			}
			return true
		}, func() {
			for key, run := range keys {
				ui.Shortcut(0, key, run)
			}
		})
	})
}

// openPopovers are the panels of the popovers showing, which have the focus apart from the window's content.
var (
	openPopovers    = []ui.Element{}
	popoversChanged = ui.NewSignal(0)
)

// keepLetterKeysOutOf a popover's panel, whose fields type letters as the window's do.
func keepLetterKeysOutOf(panel ui.Element) {
	openPopovers = append(openPopovers, panel)
	context := ui.Current()
	context.Post(func() { popoversChanged.Set(popoversChanged.Peek() + 1) })
	ui.OnCleanup(func() {
		kept := []ui.Element{}
		for _, other := range openPopovers {
			if other != panel {
				kept = append(kept, other)
			}
		}
		openPopovers = kept
		context.Post(func() { popoversChanged.Set(popoversChanged.Peek() + 1) })
	})
}

// openedBoxes are parts that Esc folds up, such as a reply box being written, newest last.
var openedBoxes []*openedBox

type openedBox struct {
	isOpen func() bool
	close  func()
}

// closeWithEscape lets Esc close this part while it shows and is open.
func closeWithEscape(isOpen func() bool, close func()) {
	box := &openedBox{isOpen: isOpen, close: close}
	openedBoxes = append(openedBoxes, box)
	ui.OnCleanup(func() {
		openedBoxes = slices.DeleteFunc(openedBoxes, func(other *openedBox) bool { return other == box })
	})
}

// goBack is Esc: it closes the one thing on top, a box being written, then the conversation, then
// an event, to-do or note open beside its page, and else leaves the bundle shown.
// Menus, popups and dialogs close themselves before Esc gets here.
func (store *appStore) goBack() {
	for index := len(openedBoxes) - 1; index >= 0; index-- {
		if openedBoxes[index].isOpen() {
			openedBoxes[index].close()
			return
		}
	}
	switch {
	case store.conversationID.Peek() != "":
		store.closeConversation()
	case shownWorkItemTodoID.Peek() != "":
		closeWorkItem()
	case store.shownEventID.Peek() != "" && store.page.Peek() == calendarPage:
		closeEvent()
	case store.shownTodoID.Peek() != "" && store.page.Peek() == todoPage:
		closeTodo()
	case store.shownNoteID.Peek() != "" && store.page.Peek() == notesPage:
		closeNote()
	case store.page.Peek() == inboxPage && store.filters.Peek().Bundle != nil:
		showBundle(nil)
	}
}
