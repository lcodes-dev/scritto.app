package feature_test

import (
	"testing"

	"go.laravel.com/httpclienttest"

	"app/tests"
)

var newestRelease = map[string]any{
	"tag_name": "v1.2.0",
	"html_url": "https://github.com/lcodes-dev/scritto-releases/releases/tag/v1.2.0",
	"assets": []map[string]any{
		{"name": "Scritto-1.2.0-mac.zip", "browser_download_url": "https://github.test/Scritto-1.2.0-mac.zip", "size": 84_000_000},
		{"name": "Scritto-1.2.0-x86_64.AppImage", "browser_download_url": "https://github.test/Scritto-1.2.0-x86_64.AppImage", "size": 96_000_000},
	},
}

func TestTheMarketingPagesShow(t *testing.T) {
	client := tests.New(t)

	client.Get("/").AssertOK().AssertSee("Try it free for 7 days").AssertSee("https://github.com/lcodes-dev/scritto.app").AssertSee("Sign in")
	client.Get("/features").AssertOK()
	client.Get("/pricing").AssertOK().AssertSee("Buy Standard").AssertSee("Buy Lifetime")
	client.Get("/terms").AssertOK().AssertSee("IT01677710194")
	client.Get("/privacy").AssertOK().AssertSee("Amazon Web Services")
}

func TestTheDownloadPageShowsTheNewestRelease(t *testing.T) {
	client := tests.New(t)
	httpclienttest.New(client).Respond("api.github.com/repos/lcodes-dev/scritto-releases/releases/latest", httpclienttest.JSON(newestRelease))

	client.Get("/download").AssertOK().AssertSee("Scritto 1.2.0").AssertSee("Scritto-1.2.0-mac.zip").AssertSee("84 MB")
}

func TestStartingADownloadPointsTheBrowserAtTheFile(t *testing.T) {
	client := tests.New(t)
	httpclienttest.New(client).Respond("api.github.com/repos/lcodes-dev/scritto-releases/releases/latest", httpclienttest.JSON(newestRelease))

	client.Get("/download/linux").AssertOK().
		AssertSee("Downloading Scritto for Linux").
		AssertSee("https://github.test/Scritto-1.2.0-x86_64.AppImage")
}

func TestWithoutGitHubTheDownloadsPointAtTheReleasesPage(t *testing.T) {
	client := tests.New(t)
	httpclienttest.New(client).Respond("api.github.com/repos/lcodes-dev/scritto-releases/releases/latest", httpclienttest.Status(500))

	client.Get("/download/mac").AssertOK().AssertSee("https://github.com/lcodes-dev/scritto-releases/releases/latest")
}

func TestAnUnknownAddressShowsTheNotFoundPage(t *testing.T) {
	client := tests.New(t)

	client.Get("/licence/renew").AssertNotFound().AssertSee("This page").AssertSee("scritto.app/licence/renew")
}

func TestGuestsAreAskedToSignInBeforeTheirAccountPages(t *testing.T) {
	client := tests.New(t)

	client.WithoutRedirects().Get("/licences").AssertRedirect("/sign-in")
	client.WithoutRedirects().Get("/feature-requests").AssertRedirect("/sign-in")
}
