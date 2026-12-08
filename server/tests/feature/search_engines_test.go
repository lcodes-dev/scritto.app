package feature_test

import (
	"testing"

	"go.laravel.com/laraveltest"

	"app/tests"
)

func TestTheHomePageDescribesScrittoForSearchEngines(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"APP_URL": "https://scritto.app"}))

	client.Get("/").AssertOK().
		AssertTitle("Scritto: email, to-dos, notes and calendar for Mac and Linux").
		AssertLink("canonical", "https://scritto.app/").
		AssertMeta("og:image", "https://scritto.app/social-card.png").
		AssertMeta("twitter:card", "summary_large_image").
		AssertMetaMissing("robots").
		AssertSchema("SoftwareApplication").
		AssertSchema("Organization").
		AssertSee(`"price":"49.00","priceCurrency":"EUR"`)
}

func TestEveryMarketingPageHasItsOwnTitleDescriptionAndAddress(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"APP_URL": "https://scritto.app"}))

	client.Get("/pricing?utm_source=newsletter").AssertOK().
		AssertTitle("Pricing: 49 EUR once, no subscription · Scritto").
		AssertMeta("description", "Scritto costs 49 EUR once, with no subscription. One licence for Mac and Linux, every account and integration included. Try it free for 7 days.").
		AssertLink("canonical", "https://scritto.app/pricing").
		AssertMeta("og:url", "https://scritto.app/pricing").
		AssertMeta("twitter:image", "https://scritto.app/social-card.png")
	client.Get("/features").AssertOK().AssertLink("canonical", "https://scritto.app/features")
	client.Get("/download").AssertOK().AssertLink("canonical", "https://scritto.app/download")
}

func TestAccountAndErrorPagesStayOutOfSearchResults(t *testing.T) {
	client := tests.New(t)

	client.Get("/sign-in").AssertOK().AssertMeta("robots", "noindex")
	client.Get("/licence/renew").AssertNotFound().AssertMeta("robots", "noindex")
}

func TestTheSitemapListsThePublicPages(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"APP_URL": "https://scritto.app"}))

	client.Get("/sitemap.xml").AssertOK().
		AssertHeader("Content-Type", "application/xml; charset=utf-8").
		AssertSee("<loc>https://scritto.app/</loc>").
		AssertSee("<loc>https://scritto.app/pricing</loc>").
		AssertDontSee("/licences")
}

func TestRobotsKeepCrawlersAwayFromTheAPIAndPointAtTheSitemap(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"APP_URL": "https://scritto.app"}))

	client.Get("/robots.txt").AssertOK().
		AssertSee("Disallow: /api/").
		AssertSee("Sitemap: https://scritto.app/sitemap.xml")
}
