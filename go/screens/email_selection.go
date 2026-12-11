package screens

import (
	"scritto/core"
	"strings"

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

// selectionWhenAddOpened is what was selected as the Add menu opened, kept while it is open
// even if the email loses its selection meanwhile.
var selectionWhenAddOpened = ui.NewSignal(emailSelection{})

// linkedPassages are, for each email read, the passages to-dos, notes and events were made from.
var linkedPassages = ui.NewSignalFunc(map[string][]core.LinkedPassage{}, func(a, b map[string][]core.LinkedPassage) bool { return false })

// pickedPassage is the passage marked in its email while the Add menu is open.
var pickedPassage = ui.NewSignal(emailSelection{})

func showLinkedPassages(messageID string, passages []core.LinkedPassage) {
	byMessage := map[string][]core.LinkedPassage{}
	for id, others := range linkedPassages.Peek() {
		byMessage[id] = others
	}
	byMessage[messageID] = passages
	linkedPassages.Set(byMessage)
}

func passagesLinkedIn(messageID string) []core.LinkedPassage {
	return linkedPassages.Get()[messageID]
}

func markPickedPassage() { pickedPassage.Set(selectionWhenAddOpened.Peek()) }

func unmarkPickedPassage() { pickedPassage.Set(emailSelection{}) }

// linkPickedPassageTo keeps the passage picked when Add opened marked in the email, linked to what was made.
func linkPickedPassageTo(kind string, itemID string) {
	picked := selectionWhenAddOpened.Peek()
	if picked.text == "" || itemID == "" {
		return
	}
	if err := store.scritto.LinkPassage(picked.messageID, picked.text, kind, itemID); err != nil {
		store.showConfirmation(err.Error())
		return
	}
	if passages, err := store.scritto.ReadLinkedPassages(picked.messageID); err == nil {
		showLinkedPassages(picked.messageID, passages)
	}
}

// openLinkedItem opens the to-do, note or event a marked passage was linked to.
func openLinkedItem(kind string, itemID string) {
	switch kind {
	case "todo":
		store.openLinked(func() { showTodo(itemID) })
	case "note":
		store.openLinked(func() { showNote(itemID) })
	case "event":
		store.openLinked(func() { showEvent(itemID) })
	}
}
