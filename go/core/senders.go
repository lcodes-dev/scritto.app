package core

// New senders and blocked ones. A sender is new while nobody decided about
// them, the person never wrote to them, and their first mail is recent.
// Mail from a blocked address or domain is hidden everywhere.

import (
	"database/sql"
	"fmt"
	"slices"
	"strings"
	"time"
)

const newForDays = 14
const mostNewSenders = 20

type NewSender struct {
	SenderAddress string `json:"senderAddress"`
	SenderName    string `json:"senderName"`
	// ConversationID is their newest conversation in the inbox.
	ConversationID string `json:"conversationId"`
	Subject        string `json:"subject"`
	Preview        string `json:"preview"`
	TimeLabel      string `json:"timeLabel"`
	// Tag is "Same company as Anna Ferri" when someone you wrote to has an address at their domain.
	Tag string `json:"tag"`
}

// sharedMailDomains are domains anyone can have an address at, so sharing one says nothing.
var sharedMailDomains = []string{
	"gmail.com",
	"googlemail.com",
	"outlook.com",
	"hotmail.com",
	"live.com",
	"yahoo.com",
	"icloud.com",
	"me.com",
	"mac.com",
	"proton.me",
	"protonmail.com",
	"fastmail.com",
	"gmx.com",
	"libero.it",
}

// fromANewSender is an SQL condition on a message called newest: nobody decided about its
// sender, the person never wrote to them, and their first mail is recent.
func fromANewSender(now time.Time) string {
	newSince := now.AddDate(0, 0, -newForDays).Unix()
	return fmt.Sprintf(`newest.sender_address NOT IN (SELECT sender_or_domain FROM sender_decisions)
         AND newest.sender_address NOT IN (SELECT email_address FROM people_i_wrote_to)
         AND newest.sender_address NOT IN (SELECT email_address FROM accounts)
         AND (SELECT min(received_at) FROM messages WHERE sender_address = newest.sender_address) >= %d`, newSince)
}

// readNewSenders is empty while the person lets new senders straight into the inbox.
func readNewSenders(runner sqlRunner, now time.Time) ([]NewSender, error) {
	isHolding, err := isSettingOn(runner, "hold_new_senders")
	if err != nil || !isHolding {
		return []NewSender{}, err
	}
	newSenders, err := queryAll(runner, func(rows *sql.Rows) (NewSender, error) {
		var sender NewSender
		var shownAt int64
		err := rows.Scan(&sender.SenderAddress, &sender.SenderName, &sender.ConversationID, &sender.Subject, &sender.Preview, &shownAt)
		sender.Subject = shownSubject(sender.Subject)
		sender.TimeLabel = shortTimeLabel(shownAt, now)
		return sender, err
	}, fmt.Sprintf(`SELECT newest.sender_address, newest.sender_name, conversations.id, newest.subject, newest.preview,
                max(conversations.shown_at) AS shown_at
         FROM conversations JOIN messages AS newest ON newest.id = conversations.newest_message_id
         WHERE conversations.is_in_inbox = 1 AND conversations.shown_at <= ?1 AND newest.mailbox = 'inbox'
           AND %s AND %s IS NULL AND %s
           AND %s
         GROUP BY newest.sender_address
         ORDER BY shown_at DESC
         LIMIT ?2`, notFromABlockedSender, bundleOfNewest, notInAnArchivedAccount, fromANewSender(now)),
		now.Unix(), mostNewSenders)
	if err != nil {
		return nil, err
	}
	for index := range newSenders {
		colleague, found, err := someoneYouWroteToAtTheSameDomain(runner, newSenders[index].SenderAddress)
		if err != nil {
			return nil, err
		}
		if found {
			newSenders[index].Tag = "Same company as " + colleague
		}
	}
	return newSenders, nil
}

func someoneYouWroteToAtTheSameDomain(runner sqlRunner, senderAddress string) (string, bool, error) {
	domain := strings.ToLower(senderAddress[strings.LastIndex(senderAddress, "@")+1:])
	if domain == "" || slices.Contains(sharedMailDomains, domain) {
		return "", false, nil
	}
	var colleague string
	found, err := queryOptional(runner, `SELECT coalesce(nullif(messages.sender_name, ''), people_i_wrote_to.email_address)
             FROM people_i_wrote_to LEFT JOIN messages ON messages.sender_address = people_i_wrote_to.email_address
             WHERE people_i_wrote_to.email_address LIKE '%@' || ?1
             ORDER BY messages.received_at DESC LIMIT 1`, []any{domain}, &colleague)
	return colleague, found, err
}
