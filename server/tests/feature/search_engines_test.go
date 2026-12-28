package feature_test

import (
	"testing"

	"go.laravel.com/laraveltest"

	"app/tests"
)

func TestTheHomePageDescribesScrittoForSearchEngines(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"APP_URL": "https://scritto.app"}))

	client.Get("/").AssertOK().
		AssertTitle("Scritto: open source mail, to-dos, notes and calendar for Mac and Linux").
		AssertLink("canonical", "https://scritto.app/").
		AssertMeta("og:image", "https://scritto.app/social-card.png").
		AssertMeta("twitter:card", "summary_large_image").
		AssertMetaMissing("robots").
		AssertSchema("SoftwareApplication").
		AssertSchema("Organization").
		AssertSee(`"price":"24.00"`).
		AssertSee(`"price":"49.00"`)
}

func TestEveryMarketingPageHasItsOwnTitleDescriptionAndAddress(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"APP_URL": "https://scritto.app"}))

	client.Get("/pricing?utm_source=newsletter").AssertOK().
		AssertTitle("Pricing: pay once, or build it yourself · Scritto").
		AssertMeta("description", "Scritto costs $24 once with a year of updates, or $49 once with every update. No subscription. Or build it yourself from source, for free.").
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
