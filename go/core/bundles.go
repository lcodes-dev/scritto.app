package core

// Bundles keep newsletters and notifications out of the inbox and Today. A
// message's bundle is guessed from its headers when it arrives; the person can
// put a sender in a bundle or keep them in the inbox (a sender decision), and
// people they wrote to are never bundled.

import (
	"database/sql"
	"fmt"
	"slices"
	"strings"
	"time"

	"scritto/mailmessage"
)

var bundles = []choicePair{{"newsletters", "Newsletters"}, {"notifications", "Notifications"}}

const sendersShownOnACard = 3

// automaticSenderNames are the words before the @ of addresses that only send automatic mail.
var automaticSenderNames = []string{
	"noreply", "no-reply", "donotreply", "do-not-reply", "notifications",
	"notification", "notify", "alerts", "alert", "mailer-daemon",
}

// guessBundle returns "notifications", "newsletters" or "".
func guessBundle(parsed *mailmessage.Message, senderAddress string) string {
	header := func(name string) (string, bool) {
		value, found := parsed.Headers.GetRaw(name)
		return strings.ToLower(strings.TrimSpace(value)), found
	}
	senderName := strings.ToLower(strings.SplitN(senderAddress, "@", 2)[0])
	autoSubmitted, hasAutoSubmitted := header("Auto-Submitted")
	if (hasAutoSubmitted && autoSubmitted != "no") || slices.Contains(automaticSenderNames, senderName) {
		return "notifications"
	}
	_, hasUnsubscribe := header("List-Unsubscribe")
	_, hasListID := header("List-Id")
	precedence, hasPrecedence := header("Precedence")
	if hasUnsubscribe || hasListID || (hasPrecedence && (precedence == "bulk" || precedence == "list")) {
		return "newsletters"
	}
	return ""
}

func bundleName(bundle string) string {
	return nameOf(bundles, bundle)
}

type BundleCard struct {
	Bundle            string `json:"bundle"`
	Name              string `json:"name"`
	ConversationCount int    `json:"conversationCount"`
	UnreadCount       int    `json:"unreadCount"`
	// Senders is "The Weekly Desk, Figma and 3 more".
	Senders   string `json:"senders"`
	TimeLabel string `json:"timeLabel"`
	// Latest are its newest unread emails, or its newest emails when all are read.
	Latest []BundleLine `json:"latest"`
}

// BundleLine is one email of a bundle, as its card shows it.
type BundleLine struct {
	Sender  string `json:"sender"`
	Subject string `json:"subject"`
}

const linesOnABundleCard = 3

// readBundleCards are the bundles with mail in the inbox (and done mail, when it shows), of one account or all,
// with their senders, newest first.
func readBundleCards(runner sqlRunner, now time.Time, accountID *string, showsDone bool) ([]BundleCard, error) {
	rows, err := runner.Query(fmt.Sprintf(`SELECT bundle, newest_sender_name, count(*), sum(unread_count > 0), max(shown_at)
         FROM conversations
         WHERE (is_in_inbox = 1 AND shown_at <= ?1 OR ?3 AND is_in_inbox = 0 AND has_mail_outside_spam) AND bundle IS NOT NULL AND NOT is_from_blocked_sender AND %s
           AND (?2 IS NULL OR account_id = ?2)
         GROUP BY bundle, newest_sender_name
         ORDER BY bundle, max(shown_at) DESC`, notInAnArchivedAccount), now.Unix(), accountID, showsDone)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	cards := []BundleCard{}
	senderNames := map[string][]string{}
	for rows.Next() {
		var bundle, senderName string
		var count, unread int
		var newestShownAt int64
		if err := rows.Scan(&bundle, &senderName, &count, &unread, &newestShownAt); err != nil {
			return nil, err
		}
		if len(cards) == 0 || cards[len(cards)-1].Bundle != bundle {
			cards = append(cards, BundleCard{Bundle: bundle, Name: bundleName(bundle), TimeLabel: shortTimeLabel(newestShownAt, now)})
		}
		card := &cards[len(cards)-1]
		card.ConversationCount += count
		card.UnreadCount += unread
		senderNames[bundle] = append(senderNames[bundle], senderName)
		card.Senders = sendersLabel(senderNames[bundle])
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	for index := range cards {
		onlyUnread := cards[index].UnreadCount > 0
		cards[index].Latest, err = queryAll(runner, func(rows *sql.Rows) (BundleLine, error) {
			var line BundleLine
			err := rows.Scan(&line.Sender, &line.Subject)
			line.Subject = shownSubject(line.Subject)
			return line, err
		}, fmt.Sprintf(`SELECT newest.sender_name, newest.subject FROM conversations
             JOIN messages AS newest ON newest.id = conversations.newest_message_id
             WHERE conversations.is_in_inbox = 1 AND conversations.shown_at <= ?1 AND conversations.bundle = ?2
               AND NOT conversations.is_from_blocked_sender AND %s
               AND (?3 IS NULL OR conversations.account_id = ?3) AND (NOT ?4 OR conversations.unread_count > 0)
             ORDER BY conversations.shown_at DESC LIMIT ?5`, notInAnArchivedAccount),
			now.Unix(), cards[index].Bundle, accountID, onlyUnread, linesOnABundleCard)
		if err != nil {
			return nil, err
		}
	}
	return cards, nil
}

func sendersLabel(senderNames []string) string {
	shownCount := min(len(senderNames), sendersShownOnACard)
	shown := strings.Join(senderNames[:shownCount], ", ")
	if more := len(senderNames) - shownCount; more > 0 {
		return fmt.Sprintf("%s and %d more", shown, more)
	}
	return shown
}
