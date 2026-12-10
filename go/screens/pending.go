package screens

import (
	"scritto/core"
)

// The parts below come with the pages that own them.

func writeEmail(newDraft core.NewDraft) {}

func openComposer(draftID string) {}

func showTodo(todoID string) {}

func showEvent(eventID string) {}

func addInvitationToCalendar(invitationID string) {}

func showBundle(bundle *string) {}

func pickedDayAndTime(timeLabel string, onChoose func(core.LaterChoice)) {}

func addAccountView(isWelcome bool) {}

func licenceView() {}

func conversationView() {}

func commandPalette() {}

func undoLastAction() {}

func shownConversation() *core.ConversationScreen { return nil }

func allowFirstNewSender() {}

func blockFirstNewSender() {}
