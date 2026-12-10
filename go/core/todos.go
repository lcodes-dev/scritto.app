package core

import (
	"database/sql"
	"time"
)

// todoColours are the colours lists and calendars can have, in the order new ones get them.
var todoColours = []string{"#2f6bff", "#16a34a", "#e08a00", "#8e4ec6", "#e5484d", "#0c8599"}

// noListColour is the grey of to-dos without a list.
const noListColour = "#9aa0aa"

// SourceEmail is the email a to-do, event or reminder was made from.
type SourceEmail struct {
	ConversationID string `json:"conversationId"`
	MessageID      string `json:"messageId"`
	SenderName     string `json:"senderName"`
	Subject        string `json:"subject"`
	TimeLabel      string `json:"timeLabel"`
	Preview        string `json:"preview"`
}

func readSourceEmail(runner sqlRunner, messageID string, now time.Time) (*SourceEmail, error) {
	email := SourceEmail{MessageID: messageID}
	var subject string
	var receivedAt int64
	found, err := queryOptional(runner, "SELECT conversation_id, sender_name, subject, received_at, preview FROM messages WHERE id = ?1",
		[]any{messageID}, &email.ConversationID, &email.SenderName, &subject, &receivedAt, &email.Preview)
	if err != nil || !found {
		return nil, err
	}
	email.Subject = shownSubject(subject)
	email.TimeLabel = shortTimeLabel(receivedAt, now)
	return &email, nil
}

func unusedColour(runner sqlRunner, table string) (string, error) {
	used, err := queryStrings(runner, "SELECT lower(colour) FROM "+table)
	if err != nil {
		return "", err
	}
	for _, colour := range todoColours {
		isUsed := false
		for _, usedColour := range used {
			if len(usedColour) >= len(colour) && usedColour[:len(colour)] == colour {
				isUsed = true
			}
		}
		if !isUsed {
			return colour, nil
		}
	}
	return todoColours[len(used)%len(todoColours)], nil
}

var _ = sql.ErrNoRows
