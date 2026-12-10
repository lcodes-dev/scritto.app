package screens

import (
	"scritto/core"
)

// The parts below come with the pages that own them.

func writeEmail(newDraft core.NewDraft) {}

func openComposer(draftID string) {}

func showTodo(todoID string) {}

func showEvent(eventID string) {}

func showNote(noteID string) {}

func addInvitationToCalendar(invitationID string) {}


func pickedDayAndTime(timeLabel string, onChoose func(core.LaterChoice)) {}



func commandPalette() {}

func undoLastAction() {}


func allowFirstNewSender() {}

func blockFirstNewSender() {}
