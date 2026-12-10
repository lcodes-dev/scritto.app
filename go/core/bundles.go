package core

// Bundles keep newsletters and notifications out of the inbox and Today. A
// message's bundle is guessed from its headers when it arrives; the person can
// put a sender in a bundle or keep them in the inbox (a sender decision), and
// people they wrote to are never bundled.

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"scritto/mailmessage"
)

var bundles = []choicePair{{"newsletters", "Newsletters"}, {"notifications", "Notifications"}}

// bundleOfNewest is an SQL expression for the bundle of a message called newest, or NULL.
const bundleOfNewest = `
    (CASE (SELECT decision FROM sender_decisions WHERE sender_or_domain = lower(newest.sender_address))
         WHEN 'newsletters' THEN 'newsletters'
         WHEN 'notifications' THEN 'notifications'
         WHEN 'allowed' THEN NULL
         ELSE CASE WHEN lower(newest.sender_address) IN (SELECT email_address FROM people_i_wrote_to) THEN NULL
                   ELSE newest.bundle_guess END
     END)`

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
}

// readBundleCards are the bundles with mail in the inbox.
func readBundleCards(runner sqlRunner, now time.Time) ([]BundleCard, error) {
	cards := []BundleCard{}
	for _, bundle := range bundles {
		rows, err := runner.Query(fmt.Sprintf(`SELECT newest.sender_name, conversations.unread_count > 0, conversations.shown_at
             FROM conversations JOIN messages AS newest ON newest.id = conversations.newest_message_id
             WHERE conversations.is_in_inbox = 1 AND conversations.shown_at <= ?1 AND %s
               AND %s AND %s = ?2
             ORDER BY conversations.shown_at DESC`, notFromABlockedSender, notInAnArchivedAccount, bundleOfNewest),
			now.Unix(), bundle.id)
		if err != nil {
			return nil, err
		}
		var senderNames []string
		count, unread := 0, 0
		var newestShownAt int64
		for rows.Next() {
			var senderName string
			var isUnread bool
			var shownAt int64
			if err := rows.Scan(&senderName, &isUnread, &shownAt); err != nil {
				rows.Close()
				return nil, err
			}
			if count == 0 {
				newestShownAt = shownAt
			}
			count++
			if isUnread {
				unread++
			}
			if !slices.Contains(senderNames, senderName) {
				senderNames = append(senderNames, senderName)
			}
		}
		rows.Close()
		if count == 0 {
			continue
		}
		cards = append(cards, BundleCard{
			Bundle:            bundle.id,
			Name:              bundle.name,
			ConversationCount: count,
			UnreadCount:       unread,
			Senders:           sendersLabel(senderNames),
			TimeLabel:         shortTimeLabel(newestShownAt, now),
		})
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
