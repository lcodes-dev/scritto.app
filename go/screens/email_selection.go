package screens

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Text selected in an email can become a to-do, a note or an event, each linked back to that email.

type emailSelection struct {
	messageID string
	text      string
}

var selectedInEmail = ui.NewSignal(emailSelection{})

// showSelectionInEmail keeps what is selected in one email; an empty selection there clears it.
func showSelectionInEmail(messageID string, text string) {
	text = strings.Join(strings.Fields(text), " ")
	if text == "" {
		if selectedInEmail.Peek().messageID == messageID {
			selectedInEmail.Set(emailSelection{})
		}
		return
	}
	selectedInEmail.Set(emailSelection{messageID: messageID, text: text})
}

// selectionActions sit in the conversation's header while text is selected in an email.
func selectionActions(selection emailSelection) {
	if selection.text == "" {
		return
	}
	ui.Row().Style(s.Align(s.Center), s.Gap(4), s.Height(36), s.Radius(radius), s.Background(colors.primarySoft), s.Padding(0, 4, 0, 12), s.MinWidth(0)).Children(func() {
		icon("quote", 13, colors.primarySoftForeground)
		ui.Text("“"+selection.text+"”").Style(textStyle(12.5, colors.primarySoftForeground), s.SingleLine(true), s.MaxWidth(220), s.MarginRight(4))
		formPopover("To-do", "To-do from the selection", "todo", func(close func()) { todoForm(selection.messageID, selection.text, close) })
		button("Note from the selection", func() {
			messageID := selection.messageID
			startNote(&messageID, selection.text)
		}, buttonOptions{shortLabel: "Note", icon: "note", look: quiet, hint: "A note quoting the selection, linked to this email"})
		formPopover("Event", "Event from the selection", "calendar", func(close func()) { eventForm(selection.messageID, selection.text, close) })
	})
}

// formPopover is a quiet button that opens a form in a popover.
func formPopover(shownLabel string, label string, iconName string, form func(close func())) {
	isOpen := ui.NewSignal(false)
	trigger := popupTrigger(shownLabel, iconName, quiet, isOpen, false).Label(label)
	ui.Popover(trigger, isOpen, func(panel ui.Element) {
		keepLetterKeysOutOf(panel)
		panel.Style(popoverPanelStyle(300))
		form(func() { isOpen.Set(false) })
	}, ui.Placement{Side: ui.SideBottom, Align: s.Start, Offset: 6})
}
