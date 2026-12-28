package feature_test

import (
	"net/url"
	"testing"

	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"

	"app/tests"
)

func newBeforeLaunch(t *testing.T) *laraveltest.Client {
	return tests.New(t, laraveltest.Env(map[string]string{"APP_URL": "https://scritto.app", "COMING_SOON": "true"}))
}

func TestBeforeLaunchTheHomePageShowsPricesButSellsNothing(t *testing.T) {
	client := newBeforeLaunch(t)

	client.Get("/").AssertOK().
		AssertSee("$24").AssertSee("$49").AssertSee("Coming soon").
		AssertSee("https://github.com/lcodes-dev/scritto.app").
		AssertDontSee("/buy").AssertDontSee("/sign-in").AssertDontSee("/download").
		AssertDontSee(`"priceCurrency"`)
}

func TestBeforeLaunchOnlyThePublicPagesOpen(t *testing.T) {
	client := newBeforeLaunch(t).WithoutRedirects()

	for _, open := range []string{"/features", "/terms", "/privacy"} {
		client.Get(open).AssertOK().AssertDontSee("/sign-in").AssertDontSee("/download")
	}
	for _, closed := range []string{"/pricing", "/download", "/download/mac", "/support", "/buy", "/buy/lifetime", "/sign-in", "/licences", "/feature-requests"} {
		client.Get(closed).AssertRedirect("/")
	}
	client.Get("/sitemap.xml").AssertOK().
		AssertSee("<loc>https://scritto.app/features</loc>").
		AssertDontSee("/pricing").AssertDontSee("/download")
}

func TestBeforeLaunchNobodyCanSignInOrBuy(t *testing.T) {
	client := newBeforeLaunch(t).WithoutRedirects()
	creem := httpclienttest.New(client)

	client.Post("/sign-in", url.Values{"email": {"anna@example.com"}}).AssertRedirect("/")
	client.Get("/buy").AssertRedirect("/")

	client.AssertDatabaseCount("users", 0)
	creem.AssertNothingSent()
}

func TestBeforeLaunchTheAppAndCreemStillReachTheServer(t *testing.T) {
	client := newBeforeLaunch(t)

	client.PostJSON("/api/start-trial", map[string]any{}).AssertBadRequest()
	client.PostJSON("/webhooks/creem", map[string]any{}).AssertUnauthorized()
}
