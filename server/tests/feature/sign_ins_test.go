package feature_test

import (
	"net/url"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/mail"
	"go.laravel.com/mailtest"

	"app/mails"
	"app/tests"
)

func TestSigningInEmailsALink(t *testing.T) {
	client := tests.New(t)
	emails := mailtest.New(client)

	client.Post("/sign-in", url.Values{"email": {" Anna@Example.com "}}).
		AssertRedirect("/sign-in/check-your-email").
		AssertSee("anna@example.com")

	emails.AssertSent(func(m mails.SignInLink, email *mail.Email) bool {
		return email.HasTo("anna@example.com") && strings.Contains(m.Link, "/sign-in/link?email=anna%40example.com")
	})
}

func TestASecondLinkWithinThirtySecondsIsRefused(t *testing.T) {
	client := tests.New(t)
	emails := mailtest.New(client)

	client.Post("/sign-in", url.Values{"email": {"anna@example.com"}}).AssertRedirect("/sign-in/check-your-email")
	client.From("/sign-in/check-your-email").Post("/sign-in", url.Values{"email": {"anna@example.com"}}).
		AssertRedirectBackWithErrors("email")

	emails.AssertSentTimes[mails.SignInLink](1)
}

func TestTheEmailedLinkSignsInAndShowsTheLicences(t *testing.T) {
	client := tests.New(t)
	link := client.TemporarySignedRoute("sign-in.link", 15*time.Minute, "email", "anna@example.com")

	client.Get(link).AssertRedirect("/licences").AssertSee("Signed in as anna@example.com").AssertAuthenticated()
	client.AssertDatabaseHas("users", db.Values{"email": "anna@example.com"})
}

func TestAChangedLinkOffersANewOne(t *testing.T) {
	client := tests.New(t)
	link := client.TemporarySignedRoute("sign-in.link", 15*time.Minute, "email", "anna@example.com")

	client.Get(strings.Replace(link, "anna", "mallory", 1)).AssertOK().
		AssertSee("This link has run out").
		AssertSee(`value="mallory@example.com"`).
		AssertGuest()
	client.AssertDatabaseEmpty("users")
}
