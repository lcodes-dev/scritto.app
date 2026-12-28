package feature_test

import (
	"testing"
	"time"

	"go.laravel.com/db"

	"app/tests"
)

func TestTheAppGetsACodeForItsKeyOnThatComputer(t *testing.T) {
	client, creem := newShop(t)
	buyLicence(t, creem, client, "ch_1", "prod_scritto")
	buyLicence(t, creem, client, "ch_2", "prod_lifetime")

	standard := grantIn(t, activate(client, " "+tests.KeyOf("ch_1")+" ", "computer-1"))
	if standard["for"] != tests.KeyOf("ch_1") || standard["computer"] != "computer-1" || standard["until"] != nil ||
		standard["updates_until"] != float64(buyingDay.AddDate(1, 0, 0).Unix()) {
		t.Errorf("signed %v", standard)
	}
	if lifetime := grantIn(t, activate(client, tests.KeyOf("ch_2"), "computer-1")); lifetime["updates_until"] != nil {
		t.Errorf("signed %v", lifetime)
	}
	client.AssertDatabaseHas("activated_computers", db.Values{"licence_id": 1, "computer": "computer-1", "computer_name": "Anna's computer-1"})
}

func TestTheSameComputerTakesOnePlaceAndAFourthNone(t *testing.T) {
	for _, sendsList := range []bool{false, true} {
		client, creem := newShop(t)
		creem.SendsInstanceList = sendsList
		buyLicence(t, creem, client, "ch_1", "prod_scritto")
		key := tests.KeyOf("ch_1")

		for _, computer := range []string{"one", "one", "two", "three", "one"} {
			activate(client, key, computer).AssertOK()
		}
		activate(client, key, "four").AssertForbidden().
			AssertJSONPath("reason", "no_place_left").
			AssertJSONPath("message", "This licence key is already used on as many computers as it allows. You can free one on scritto.app/licences.")

		client.AssertDatabaseCount("activated_computers", 3)
		if creem.ActiveComputers(key) != 3 {
			t.Errorf("Creem counts %d", creem.ActiveComputers(key))
		}
	}
}

func TestARefusalByCreemIsTheLimitOnlyWhenTheKeyIsFull(t *testing.T) {
	client, creem := newShop(t)
	buyLicence(t, creem, client, "ch_1", "prod_scritto")
	key := tests.KeyOf("ch_1")
	for _, computer := range []string{"one", "two", "three"} {
		activate(client, key, computer).AssertOK()
	}
	// Three places are taken on Creem, but the site knows of none.
	if _, err := db.Table("activated_computers").Delete(client.Context()); err != nil {
		t.Fatal(err)
	}

	activate(client, key, "four").AssertForbidden().AssertJSONPath("reason", "no_place_left")

	creem.TurnOff(key)
	activate(client, key, "four").AssertForbidden().AssertJSONPath("reason", "turned_off")
}

func TestATroubleOnCreemsSideHasNoReason(t *testing.T) {
	client, creem := newShop(t)
	buyLicence(t, creem, client, "ch_1", "prod_scritto")
	creem.IsDown = true

	activate(client, tests.KeyOf("ch_1"), "one").AssertStatus(502).
		AssertJSONPath("message", "The licence couldn't be checked just now. Please try again later.").
		AssertJSONMissingPath("reason")
	client.AssertDatabaseEmpty("activated_computers")
}

func TestAnUnknownKeyAndOneThatIsOnlyKnownToCreem(t *testing.T) {
	client, creem := newShop(t)
	creem.Pay("ch_1", "prod_scritto", annasEmail, 2400, nil)

	activate(client, "MISTYPED", "one").AssertNotFound().AssertJSONPath("reason", "unknown_key").
		AssertJSONPath("message", "This licence key isn't right. Please copy it again from your email.")
	activate(client, tests.KeyOf("ch_1"), "one").AssertStatus(502).AssertJSONMissingPath("reason")
	if creem.ActiveComputers(tests.KeyOf("ch_1")) != 0 {
		t.Error("a place was taken")
	}
}

func TestAKeyOrAComputerThatIsMissingIsNotSentToCreem(t *testing.T) {
	client, creem := newShop(t)

	activate(client, "  ", "one").AssertBadRequest().AssertJSONPath("message", "Type the licence key from your email.")
	activate(client, "KEY", "").AssertBadRequest().AssertJSONPath("reason", "invalid_request")
	refresh(client, "KEY", "").AssertBadRequest().AssertJSONPath("reason", "invalid_request")
	creem.AssertNothingSent()
}

func TestRefreshingFollowsWhatWasBoughtWithoutTakingAPlace(t *testing.T) {
	client, creem := newShop(t)
	buyLicence(t, creem, client, "ch_1", "prod_scritto")
	key := tests.KeyOf("ch_1")
	activate(client, key, "one").AssertOK()
	updatesUntil := func() any { return grantIn(t, refresh(client, key, "one"))["updates_until"] }

	if got := updatesUntil(); got != float64(buyingDay.AddDate(1, 0, 0).Unix()) {
		t.Errorf("Standard has updates until %v", got)
	}
	buyExtra(t, creem, "ch_2", "prod_renewal")
	if got := updatesUntil(); got != float64(buyingDay.AddDate(2, 0, 0).Unix()) {
		t.Errorf("another year gives updates until %v", got)
	}
	buyExtra(t, creem, "ch_3", "prod_upgrade")
	if got := updatesUntil(); got != nil {
		t.Errorf("Lifetime has updates until %v", got)
	}

	// The end of the updates is no reason to refuse a code.
	creem.SendRefund("ch_3", 0).AssertOK()
	creem.SendRefund("ch_2", 0).AssertOK()
	client.Travel(2 * 365 * 24 * time.Hour)
	if got := updatesUntil(); got != float64(buyingDay.AddDate(1, 0, 0).Unix()) {
		t.Errorf("after its year Standard has updates until %v", got)
	}

	refresh(client, key, "two").AssertForbidden().AssertJSONPath("reason", "computer_removed")
	client.AssertDatabaseCount("activated_computers", 1)
	refresh(client, "MISTYPED", "one").AssertNotFound().AssertJSONPath("reason", "unknown_key")
	creem.SendRefund("ch_1", 0).AssertOK()
	refresh(client, key, "one").AssertForbidden().AssertJSONPath("reason", "refunded")
}

func TestTheAPIIsRateLimited(t *testing.T) {
	client, _ := newShop(t)
	for range 20 {
		refresh(client, "MISTYPED", "one").AssertNotFound()
	}

	refresh(client, "MISTYPED", "one").AssertTooManyRequests()
}
