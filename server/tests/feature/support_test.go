package feature_test

import (
	"net/url"
	"strings"
	"testing"

	"go.laravel.com/mail"
	"go.laravel.com/mailtest"

	"app/database/factories"
	"app/mails"
	"app/tests"
)

func TestTheSupportFormEmailsContactWithAReplyAddress(t *testing.T) {
	client := tests.New(t)
	emails := mailtest.New(client)

	client.Post("/support", url.Values{
		"email": {"anna@example.com"}, "subject": {"Gmail won't sync"}, "computer": {"Linux"},
		"scritto_version": {"1.2.0"}, "message": {"Since this morning."},
	}).AssertOK().AssertSee("I’ll answer by").AssertSee("Gmail won&#39;t sync")

	emails.AssertSent(func(m mails.SupportMessage, email *mail.Email) bool {
		return email.HasTo("contact@scritto.app") && email.ReplyTo[0].Email == "anna@example.com" &&
			email.Subject == "Gmail won't sync" && strings.Contains(email.Text, "Computer: Linux") && strings.Contains(email.Text, "Since this morning.")
	})
}

func TestTheSupportFormNeedsASubjectAndMessage(t *testing.T) {
	client := tests.New(t)

	client.From("/support").Post("/support", url.Values{"email": {"anna@example.com"}, "computer": {"Mac"}}).
		AssertRedirectBackWithErrors("subject", "message")
}

func TestTheSupportFormKnowsTheSignedInEmail(t *testing.T) {
	client := tests.New(t)
	anna := client.Create(factories.User)

	client.ActingAs(&anna).Get("/support").AssertOK().AssertSee(`value="` + anna.Email + `"`).AssertDontSee("Your email")
}
