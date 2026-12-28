package feature_test

import (
	"net/url"
	"testing"

	"app/tests"
)

func TestAFirstVisitGetsBloodOnBlack(t *testing.T) {
	client := tests.New(t)

	client.Get("/").AssertOK().AssertSee(`data-theme="blood"`)
}

func TestThePickedThemeIsWornByEveryPage(t *testing.T) {
	client := tests.New(t)

	client.WithoutRedirects().Post("/theme", url.Values{"theme": {"cutout"}}).AssertCookie("theme", "cutout")

	client.WithCookie("theme", "cutout").Get("/privacy").AssertOK().
		AssertSee(`data-theme="cutout"`).
		AssertSee("You read this one in Cutout.")
}

func TestAnUnknownThemeIsRefusedAndAnUnknownCookieIgnored(t *testing.T) {
	client := tests.New(t)

	client.Post("/theme", url.Values{"theme": {"neon"}}).AssertUnprocessable()
	client.WithCookie("theme", "neon").Get("/").AssertOK().AssertSee(`data-theme="blood"`)
}
