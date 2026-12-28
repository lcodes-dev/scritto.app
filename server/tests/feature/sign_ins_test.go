package feature_test

import (
	"net/url"
	"regexp"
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

func TestTheSameIsSaidWhetherOrNotAnybodyBoughtWithTheAddress(t *testing.T) {
	client, creem := newShop(t)
	buyLicence(t, creem, client, "ch_1", "prod_scritto")
	pageFor := func(email string) string {
		page := client.NewBrowser().Post("/sign-in", url.Values{"email": {email}}).AssertRedirect("/sign-in/check-your-email")
		return strings.ReplaceAll(page.AssertSee(email).Body, email, "")
	}

	csrf := regexp.MustCompile(`name="_token" value="[^"]*"`)
	if csrf.ReplaceAllString(pageFor("anna@example.com"), "") != csrf.ReplaceAllString(pageFor("ben@example.com"), "") {
		t.Error("the page tells buyers from others")
	}
}

func TestTheLinkSignsInOnceInTheBrowserThatAskedForIt(t *testing.T) {
	client := tests.New(t)
	emails := mailtest.New(client)
	client.Post("/sign-in", url.Values{"email": {"anna@example.com"}})
	var link string
	emails.AssertSent(func(m mails.SignInLink, _ *mail.Email) bool { link = m.Link; return true })

	client.Get(link).AssertRedirect("/licences").AssertSee("anna@example.com").AssertAuthenticated()
	client.AssertDatabaseHas("users", db.Values{"email": "anna@example.com"})

	client.Post("/sign-out", nil).AssertRedirect("/").AssertGuest()
	client.Get(link).AssertOK().AssertSee("One more click")
	client.Post(link, nil).AssertOK().AssertSee("This link has").AssertGuest()
	unsigned, signature, _ := strings.Cut(link, "&signature=")
	client.Post(unsigned+"&signature="+strings.ToUpper(signature), nil).AssertOK().AssertSee("This link has").AssertGuest()
}

func TestAnotherBrowserAsksForOneMoreClick(t *testing.T) {
	client := tests.New(t)
	link := client.TemporarySignedRoute("sign-in.link", 15*time.Minute, "email", "anna@example.com")

	client.Get(link).AssertOK().AssertSee("One more click").AssertGuest()
	client.Post(link, nil).AssertRedirect("/licences").AssertAuthenticated()
}

func TestAChangedOrOldLinkOffersANewOne(t *testing.T) {
	client := tests.New(t)
	link := client.TemporarySignedRoute("sign-in.link", 15*time.Minute, "email", "anna@example.com")
	changed := strings.Replace(link, "anna", "mallory", 1)

	client.Get(changed).AssertOK().AssertSee("This link has").AssertSee(`value="mallory@example.com"`)
	client.Post(changed, nil).AssertOK().AssertSee("This link has")
	client.Travel(16 * time.Minute)
	client.Post(link, nil).AssertOK().AssertSee("This link has").AssertGuest()
	client.AssertDatabaseEmpty("users")
}
