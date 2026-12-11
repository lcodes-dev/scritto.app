package screens

import (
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
