package feature_test

import (
	"net/url"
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

	client.Post("/support", url.Values{"email": {"anna@example.com"}, "message": {"Gmail won't sync."}}).
		AssertRedirect("/support").
		AssertSee("we got your message")

	emails.AssertSent(func(m mails.SupportMessage, email *mail.Email) bool {
		return email.HasTo("contact@scritto.app") && email.ReplyTo[0].Email == "anna@example.com" && email.Text == "Gmail won't sync."
	})
}

func TestTheSupportFormKnowsTheLoggedInEmail(t *testing.T) {
	client := tests.New(t)
	anna := client.Create(factories.User)

	client.ActingAs(&anna).Get("/support").AssertOK().AssertSee(`value="` + anna.Email + `"`)
}
