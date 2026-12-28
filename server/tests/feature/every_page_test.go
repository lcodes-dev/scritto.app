package feature_test

import (
	"testing"
	"time"

	"app/tests"
	"app/themes"
)

func TestEveryPageShowsInEveryTheme(t *testing.T) {
	client, creem := newShop(t)
	buyLicence(t, creem, client, "ch_1", "prod_scritto")
	buyLicence(t, creem, client, "ch_2", "prod_scritto")
	buyExtra(t, creem, "ch_3", "prod_upgrade")
	buyLicence(t, creem, client, "ch_4", "prod_scritto")
	creem.SendRefund("ch_4", 0).AssertOK()
	activate(client, tests.KeyOf("ch_1"), "MacBook").AssertOK()
	anna := signedIn(client, annasEmail)
	asker, stranger := client.NewBrowser(), signedIn(client.NewBrowser(), "ben@example.com")
	creem.Pay("ch_5", "prod_scritto", annasEmail, 2400, nil)
	creem.Change("ch_5", "status", "processing")
	link := client.TemporarySignedRoute("sign-in.link", 15*time.Minute, "email", annasEmail)

	for _, theme := range themes.All {
		worn := `data-theme="` + theme.Slug + `"`
		for _, address := range []string{
			"/", "/features", "/pricing", "/download", "/download/mac", "/download/linux", "/support", "/terms", "/privacy",
			"/sign-in", "/sign-in/link?email=anna@example.com", link,
			"/buy/thank-you?checkout_id=ch_1", "/buy/thank-you?checkout_id=ch_5",
		} {
			asker.WithCookie("theme", theme.Slug).Get(address).AssertOK().AssertSee(worn)
		}
		for _, address := range []string{"/licences", "/feature-requests", "/feature-requests/new"} {
			anna.WithCookie("theme", theme.Slug).Get(address).AssertOK().AssertSee(worn)
		}
		stranger.WithCookie("theme", theme.Slug).Get("/licences").AssertOK().AssertSee(worn)
		client.Travel(time.Minute)
	}
}
