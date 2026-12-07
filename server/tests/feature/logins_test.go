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

func TestLoggingInEmailsALink(t *testing.T) {
	client := tests.New(t)
	emails := mailtest.New(client)

	client.Post("/login", url.Values{"email": {" Anna@Example.com "}}).
		AssertRedirect("/login/check-your-email").
		AssertSee("anna@example.com")

	emails.AssertSent(func(m mails.LoginLink, email *mail.Email) bool {
		return email.HasTo("anna@example.com") && strings.Contains(m.Link, "/login/link?email=anna%40example.com")
	})
}

func TestTheEmailedLinkLogsInAndCreatesTheAccount(t *testing.T) {
	client := tests.New(t)
	link := client.TemporarySignedRoute("login.link", 30*time.Minute, "email", "anna@example.com")

	client.Get(link).AssertRedirect("/account").AssertSee("anna@example.com").AssertAuthenticated()
	client.AssertDatabaseHas("users", db.Values{"email": "anna@example.com"})
}

func TestAChangedLinkDoesNotLogIn(t *testing.T) {
	client := tests.New(t)
	link := client.TemporarySignedRoute("login.link", 30*time.Minute, "email", "anna@example.com")

	client.Get(strings.Replace(link, "anna", "mallory", 1)).AssertForbidden()
	client.AssertDatabaseEmpty("users")
}
