package feature_test

import (
	"testing"
	"time"

	"go.laravel.com/httpclienttest"

	"app/tests"
)

func TestTheLicencesPageShowsTheLicenceAndItsComputers(t *testing.T) {
	client, creem := newShop(t)
	buyLicence(t, creem, client, "ch_1", "prod_scritto")
	activate(client, tests.KeyOf("ch_1"), "MacBook").AssertOK()

	signedIn(client, annasEmail).Get("/licences").AssertOK().
		AssertSee("Scritto Standard").
		AssertSee("Bought 28 December 2026 for $24").
		AssertSee(`data-copy="` + tests.KeyOf("ch_1") + `"`).
		AssertSee("Anna&#39;s MacBook").
		AssertSee("1 of 3 in use").
		AssertSee("2 places free").
		AssertSee("Included until 28 December 2027").
		AssertSee("Another year, $24").AssertSee("28 December 2028").
		AssertSee("Lifetime, $25")
}

func TestTheLicencesPageAfterTheYearOffersTheVersionsOfThatYear(t *testing.T) {
	client, creem := newShop(t)
	release := func(version, day string) map[string]any {
		return map[string]any{
			"tag_name": "v" + version, "html_url": "https://github.test/v" + version, "published_at": day + "T10:00:00Z",
			"assets": []map[string]any{{"name": "Scritto-" + version + "-mac.zip", "browser_download_url": "https://github.test/Scritto-" + version + "-mac.zip", "size": 84_000_000}},
		}
	}
	creem.Respond("api.github.com/repos/lcodes-dev/scritto-releases/releases/latest", httpclienttest.JSON(release("1.16.0", "2028-01-10")))
	creem.Respond("api.github.com/repos/lcodes-dev/scritto-releases/releases?per_page=100", httpclienttest.JSON([]any{
		release("1.16.0", "2028-01-10"), release("1.14.0", "2027-12-20"), release("1.13.0", "2027-11-20"),
	}))
	buyLicence(t, creem, client, "ch_1", "prod_scritto")
	client.TravelTo(time.Date(2028, 1, 20, 9, 0, 0, 0, time.UTC))

	signedIn(client, annasEmail).Get("/licences").AssertOK().
		AssertSee("Scritto 1.14.0 is yours for good").
		AssertSee("Scritto 1.16.0 is out").
		AssertSee("Runs from today until").AssertSee("20 January 2029").
		AssertSee("Download Scritto 1.14.0").AssertSee("https://github.test/Scritto-1.14.0-mac.zip")
}

func TestALifetimeLicenceHasNothingToBuyAndListsItsPayments(t *testing.T) {
	client, creem := newShop(t)
	buyLicence(t, creem, client, "ch_1", "prod_scritto")
	client.TravelTo(time.Date(2027, 3, 12, 9, 0, 0, 0, time.UTC))
	buyExtra(t, creem, "ch_2", "prod_upgrade")

	signedIn(client, annasEmail).Get("/licences").AssertOK().
		AssertSee("Scritto Lifetime").AssertSee("Since 12 March 2027").
		AssertSee("Every update included").
		AssertSee("Lifetime, $25").AssertSee("Standard, $24").
		AssertDontSee("Add a year").AssertDontSee("Move to Lifetime")
}

func TestARefundedLicenceSaysSoWithoutItsKey(t *testing.T) {
	client, creem := newShop(t)
	buyLicence(t, creem, client, "ch_1", "prod_scritto")
	creem.SendRefund("ch_1", 0).AssertOK()

	signedIn(client, annasEmail).Get("/licences").AssertOK().
		AssertSee("Refunded 28 December 2026").
		AssertDontSee(tests.KeyOf("ch_1")).AssertDontSee("Add a year")
}

func TestPeopleSeeOnlyTheirOwnLicences(t *testing.T) {
	client, creem := newShop(t)
	buyLicence(t, creem, client, "ch_1", "prod_scritto")
	activate(client, tests.KeyOf("ch_1"), "MacBook").AssertOK()
	stranger := signedIn(client, "ben@example.com")

	stranger.Get("/licences").AssertOK().AssertSee("No licence on this email").AssertDontSee(tests.KeyOf("ch_1"))
	stranger.Get("/purchases/1/receipt").AssertNotFound()
	stranger.Delete("/computers/1").AssertNotFound()
	client.AssertDatabaseCount("activated_computers", 1)
}

func TestTheReceiptOpensCreemsCustomerPage(t *testing.T) {
	client, creem := newShop(t)
	buyLicence(t, creem, client, "ch_1", "prod_scritto")

	signedIn(client, annasEmail).WithoutRedirects().Get("/purchases/1/receipt").
		AssertRedirect("https://creem.test/portal/cust_" + annasEmail)
}

func TestRemovingAComputerFreesItsPlace(t *testing.T) {
	client, creem := newShop(t)
	buyLicence(t, creem, client, "ch_1", "prod_scritto")
	key := tests.KeyOf("ch_1")
	activate(client, key, "MacBook").AssertOK()

	signedIn(client, annasEmail).From("/licences").Delete("/computers/1").
		AssertRedirect("/licences").
		AssertSee("Anna&#39;s MacBook no longer uses this licence.")

	if creem.ActiveComputers(key) != 0 {
		t.Error("Creem still counts the computer")
	}
	refresh(client, key, "MacBook").AssertForbidden().AssertJSONPath("reason", "computer_removed")
	activate(client, key, "MacBook").AssertOK()
}

func TestAComputerThatCreemHasAlreadyFreedCanBeRemoved(t *testing.T) {
	for name, freeOnCreem := range map[string]string{"deactivated": "", "unknown": "lki_other"} {
		client, creem := newShop(t)
		buyLicence(t, creem, client, "ch_1", "prod_scritto")
		activate(client, tests.KeyOf("ch_1"), "MacBook").AssertOK()
		creem.FreeOutside(tests.KeyOf("ch_1"), freeOnCreem)

		signedIn(client, annasEmail).From("/licences").Delete("/computers/1").AssertRedirect("/licences")
		if client.AssertDatabaseEmpty("activated_computers"); t.Failed() {
			t.Fatal(name)
		}
	}
}

func TestAComputerStaysListedWhenCreemIsDown(t *testing.T) {
	client, creem := newShop(t)
	buyLicence(t, creem, client, "ch_1", "prod_scritto")
	activate(client, tests.KeyOf("ch_1"), "MacBook").AssertOK()
	creem.IsDown = true

	signedIn(client, annasEmail).Delete("/computers/1").AssertServerError()
	client.AssertDatabaseCount("activated_computers", 1)
}
