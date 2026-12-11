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
	return fmt.Sprintf(`conversations.shown_at >= %d
         AND conversations.newest_sender_address NOT IN (SELECT sender_or_domain FROM sender_decisions)
         AND conversations.newest_sender_address NOT IN (SELECT email_address FROM people_i_wrote_to)
         AND conversations.newest_sender_address NOT IN (SELECT email_address FROM accounts)
         AND (SELECT min(received_at) FROM messages WHERE sender_address = conversations.newest_sender_address) >= %d`, newSince, newSince)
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
           AND NOT conversations.is_from_blocked_sender AND conversations.bundle IS NULL AND %s
           AND %s
         GROUP BY newest.sender_address
         ORDER BY shown_at DESC
         LIMIT ?2`, notInAnArchivedAccount, fromANewSender(now)),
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

// decideAboutSender keeps the decision ("" takes it back) and sorts the sender's conversations again.
func decideAboutSender(runner sqlRunner, senderOrDomain string, decision string) error {
	var err error
	if decision == "" {
		_, err = runner.Exec("DELETE FROM sender_decisions WHERE sender_or_domain = ?1", senderOrDomain)
	} else {
		_, err = runner.Exec(`INSERT INTO sender_decisions (sender_or_domain, decision) VALUES (?1, ?2)
             ON CONFLICT (sender_or_domain) DO UPDATE SET decision = ?2`, senderOrDomain, decision)
	}
	if err != nil {
		return err
	}
	return sortConversationsFrom(runner, senderOrDomain)
}

// sortConversationsFrom works out again the bundle and blocked state of the conversations whose
// newest email is from the sender, or from anyone at "@domain".
func sortConversationsFrom(runner sqlRunner, senderOrDomain string) error {
	fromThem := "newest_sender_address = ?1"
	if strings.HasPrefix(senderOrDomain, "@") {
		fromThem = "newest_sender_address LIKE '%' || ?1"
	}
	_, err := runner.Exec(`UPDATE conversations
         SET (bundle, is_from_blocked_sender) = (SELECT bundle, is_from_blocked_sender FROM message_sorting
                                                 WHERE message_id = conversations.newest_message_id)
         WHERE `+fromThem, senderOrDomain)
	return err
}
