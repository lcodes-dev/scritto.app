package screens

import (
	"context"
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
		resetConversationState()
		resetTodoState()
		resetCalendarState()
		resetNotesState()
		sendersDecided = screenSignal(0)
		resetSettingsState()
		store.ctx = ctx
		store.keepScreensUpToDate(ctx)
		bindKeys()
		themedWindow(colorsBackground, appContent)
	}
}

func colorsBackground() s.Color { return colors.background }

// themedWindow draws a window's content in the chosen theme and appearance, again as they change.
func themedWindow(background func() s.Color, content func()) {
	ui.DynamicOn(func() string {
		chosen := store.settings.Get()
		return chosen.Theme + " " + chosen.Appearance
	}, func(string) {
		chosen := store.settings.Peek()
		showLook(chosen.Theme, chosen.Appearance)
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
			ui.Show(func() bool { return store.conversationID.Get() != "" }, conversationView)
			confirmationToast()
			commandPalette()
		})
	})
}

// pageViews are the pages by name; each page's file adds its own.
var pageViews = map[page]func(){
	todayPage: todayView,
}

func currentPage() {
	ui.DynamicOn(func() page {
		shown := store.page.Get()
		if shown == laterPage || shown == archivedAccountPage {
			return inboxPage
		}
		return shown
	}, func(shown page) {
		if view, ok := pageViews[shown]; ok {
			view()
			return
		}
		ui.Column().Style(s.Grow(1)).Children(func() {
			pageHeader(pageNames[shown], nil, nil)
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
	shown := func() string { return store.conversationID.Peek() }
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
	ui.Shortcut(0, ui.KeyC, func() { writeEmail(core.NewDraft{Type: "new"}) })
	ui.Shortcut(0, ui.KeyE, func() {
		if conversation := shownConversation(); conversation != nil && conversation.IsInInbox {
			store.performAndClose(core.UserAction{Type: "archiveConversation", ConversationID: conversation.ConversationID})
		}
	})
	ui.Shortcut(0, ui.KeyU, func() {
		if id := shown(); id != "" {
			store.performAndClose(core.UserAction{Type: "markConversationAsUnread", ConversationID: id})
		}
	})
	ui.Shortcut(0, ui.KeyR, func() {
		if conversation := shownConversation(); conversation != nil {
			writeEmail(core.NewDraft{Type: "reply", MessageID: conversation.ShownMessage.MessageID})
		}
	})
	ui.Shortcut(0, ui.KeyA, func() {
		if conversation := shownConversation(); conversation != nil {
			writeEmail(core.NewDraft{Type: "reply", MessageID: conversation.ShownMessage.MessageID, ToEveryone: true})
		} else if store.page.Peek() == newSendersPage {
			allowFirstNewSender()
		}
	})
	ui.Shortcut(0, ui.KeyB, func() {
		if shown() == "" && store.page.Peek() == newSendersPage {
			blockFirstNewSender()
		}
	})
	ui.Shortcut(0, ui.KeyF, func() {
		if conversation := shownConversation(); conversation != nil {
			writeEmail(core.NewDraft{Type: "forward", MessageID: conversation.ShownMessage.MessageID})
		}
	})
}

// goBack is Esc: it closes the conversation, else leaves the bundle shown.
func (store *appStore) goBack() {
	if store.conversationID.Peek() != "" {
		store.closeConversation()
	} else if store.page.Peek() == inboxPage && store.filters.Peek().Bundle != nil {
		showBundle(nil)
	}
}
