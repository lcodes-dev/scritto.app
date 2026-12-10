package core

import (
	"testing"

	"scritto/mailmessage"
)

func guess(t *testing.T, headers string, senderAddress string) string {
	raw := "From: " + senderAddress + "\r\n" + headers + "Subject: Hi\r\n\r\nHello\r\n"
	parsed, _ := mailmessage.Parse([]byte(raw))
	return guessBundle(parsed, senderAddress)
}

func TestAutomaticMailIsANotificationAndListMailANewsletter(t *testing.T) {
	expectEqual(t, guess(t, "Auto-Submitted: auto-generated\r\n", "builds@ci.example"), "notifications")
	expectEqual(t, guess(t, "", "no-reply@shop.example"), "notifications")
	expectEqual(t, guess(t, "List-Unsubscribe: <https://news.example/u>\r\n", "letters@news.example"), "newsletters")
	expectEqual(t, guess(t, "Precedence: bulk\r\n", "team@news.example"), "newsletters")
	expectEqual(t, guess(t, "Auto-Submitted: no\r\n", "anna@example.com"), "")
}

func TestACardNamesTheFirstSendersAndCountsTheRest(t *testing.T) {
	expectEqual(t, sendersLabel([]string{"Figma"}), "Figma")
	expectEqual(t, sendersLabel([]string{"The Weekly Desk", "Figma", "Stripe", "Notion", "Linear"}),
		"The Weekly Desk, Figma, Stripe and 2 more")
}
