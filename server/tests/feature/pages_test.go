package feature_test

import (
	"testing"

	"app/tests"
)

func TestTheHomePageOffersBuyingAndDownloading(t *testing.T) {
	client := tests.New(t)

	client.Get("/").AssertOK().AssertSee("Buy Scritto").AssertSee("Download").AssertSee("contact@scritto.app")
}

func TestTheDownloadPageLinksToTheReleases(t *testing.T) {
	client := tests.New(t)

	client.Get("/download").AssertOK().
		AssertSee("Download for Mac").
		AssertSee("Download for Linux").
		AssertSee("https://github.com/lcodes-dev/scritto-releases/releases/latest")
}

func TestGuestsAreAskedToLogInBeforeTheirAccount(t *testing.T) {
	client := tests.New(t)

	client.WithoutRedirects().Get("/account").AssertRedirect("/login")
	client.WithoutRedirects().Get("/buy").AssertRedirect("/login")
	client.WithoutRedirects().Get("/feature-requests").AssertRedirect("/login")
}
