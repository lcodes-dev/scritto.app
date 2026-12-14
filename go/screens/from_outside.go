package screens

import (
	"log"
	"strings"

	"github.com/egoist/mygo"

	"scritto/core"
)

// waitingUntilTheAppShows are what was opened from outside before the window showed the app.
var waitingUntilTheAppShows []func()

func whenTheAppShows(open func()) {
	if store == nil {
		waitingUntilTheAppShows = append(waitingUntilTheAppShows, open)
		return
	}
	open()
}

func openWhatWaitedUntilTheAppShowed() {
	for _, open := range waitingUntilTheAppShows {
		open()
	}
	waitingUntilTheAppShows = nil
}

// BringTheWindowForward is for a second start of Scritto: the one already open comes forward.
func BringTheWindowForward() {
	if MainWindow != nil {
		MainWindow.Focus()
	}
}

// OpenNotification opens what a pressed notification is about: "conversation:<id>",
// "todo:<id>" or "event:<id>".
func OpenNotification(opens string) {
	kind, id, _ := strings.Cut(opens, ":")
	inTheWindow(func() {
		BringTheWindowForward()
		switch kind {
		case "conversation":
			store.goToPage(todayPage)
			store.showConversation(id)
		case "inbox":
			store.goToPage(inboxPage)
			store.showConversation(id)
		case "newsender":
			newSenderToShowFirst.Set(id)
			store.goToPage(newSendersPage)
		case "todo":
			if detail, err := store.scritto.ReadTodoDetail(id); err == nil && detail != nil && detail.Imported != nil && opensOnItsOwnPage(detail.Imported.Service) {
				store.goToPage(todoPage)
				showWorkItem(id)
				return
			}
			showTodo(id)
		case "event":
			showEvent(id)
		}
	})
}

// inTheWindow runs open where the window's views can be changed, once the app shows: a notification's
// press and a link from another app come from outside it.
func inTheWindow(open func()) {
	whenTheAppShows(func() {
		if MainWindow == nil {
			open()
			return
		}
		MainWindow.Update(open)
	})
}

// WriteEmailFromMailtoLink opens a composer for a mailto: link, once Scritto has a licence and an account.
func WriteEmailFromMailtoLink(link string) {
	inTheWindow(func() {
		if !store.licence.Peek().IsLicensed || !store.hasAccounts.Peek() {
			return
		}
		writeEmail(core.NewDraft{Type: "mailto", Link: link})
	})
}

// showDueNotifications runs off the UI thread: on a Mac, the first one waits for the person to allow them.
func (store *appStore) showDueNotifications() {
	due, err := store.scritto.TakeDueNotifications()
	if err != nil {
		return
	}
	for _, notification := range due {
		showNotification(notification.Opens, notification.Title, notification.Body)
	}
}

// showNotification shows a system notification and notes why one couldn't be shown.
func showNotification(opens string, title string, body string) error {
	err := mygo.NewNotification(mygo.NotificationOptions{ID: opens, Title: title, Body: body}).Show()
	if err != nil {
		log.Printf("notification %q not shown: %v", title, err)
	}
	return err
}
