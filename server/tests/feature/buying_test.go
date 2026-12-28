package feature_test

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"

	"app/tests"
)

func TestBuyingStartsACheckoutWithoutAnAccount(t *testing.T) {
	for address, productID := range map[string]string{"/buy": "prod_scritto", "/buy/lifetime": "prod_lifetime"} {
		client, creem := newShop(t)

		client.WithoutRedirects().Get(address).AssertRedirect("https://checkout.creem.test/ch_new")

		creem.AssertSent(func(request *httpclienttest.Request) bool {
			return request.HasHeader("x-api-key", "creem-test-key") &&
				request.Data()["product_id"] == productID &&
				request.Data()["metadata"] == nil &&
				strings.HasSuffix(request.Data()["success_url"].(string), "/buy/thank-you")
		})
	}
}

func TestStandardComesWithAYearOfUpdatesAndLifetimeWithAll(t *testing.T) {
	client, creem := newShop(t)
	standard := buyLicence(t, creem, client, "ch_1", "prod_scritto")
	lifetime := buyLicence(t, creem, client, "ch_2", "prod_lifetime")

	assertUpdatesUntil(t, client, "2027-12-28")
	if standard.BuyerEmail != annasEmail || standard.Purchases[0].AmountPaid() != "$24" {
		t.Errorf("saved %+v", standard)
	}
	if !lifetime.Terms().IsLifetime || lifetime.Purchases[0].AmountPaid() != "$49" {
		t.Errorf("saved %+v", lifetime)
	}
}

func TestThePurchaseIsSavedOnceWhicheverWayItArrives(t *testing.T) {
	const thankYou = "/buy/thank-you?checkout_id=ch_1"
	for _, order := range []string{"webhook first", "thank-you page first"} {
		client, creem := newShop(t)
		creem.Pay("ch_1", "prod_scritto", "Anna@Example.com", 2400, nil)
		if order == "webhook first" {
			creem.SendCompleted("ch_1").AssertOK()
		}
		for range 2 {
			client.Get(thankYou).AssertOK().AssertSee("KEY").AssertSee("$24, paid once").AssertSee("28 December 2027")
			creem.SendCompleted("ch_1").AssertOK()
		}

		client.AssertDatabaseCount("licences", 1).AssertDatabaseCount("purchases", 1)
		client.AssertDatabaseHas("licences", db.Values{"buyer_email": annasEmail, "licence_key": tests.KeyOf("ch_1")})
	}
}

func TestTheThankYouPageWaitsForThePayment(t *testing.T) {
	client, creem := newShop(t)
	creem.Pay("ch_1", "prod_scritto", annasEmail, 2400, nil)
	creem.Change("ch_1", "status", "processing")
	thankYou := func() string {
		return client.Get("/buy/thank-you?checkout_id=ch_1").AssertOK().AssertHeader("Cache-Control", "no-store").Body
	}

	if page := thankYou(); !strings.Contains(page, "Almost there") || !strings.Contains(page, `http-equiv="refresh"`) || strings.Contains(page, "KEY-") {
		t.Error("the page doesn't wait")
	}
	creem.SendCompleted("ch_1").AssertServerError()
	client.AssertDatabaseEmpty("licences")

	creem.IsDown = true
	if !strings.Contains(thankYou(), "Almost there") {
		t.Error("the page doesn't wait while Creem is down")
	}

	creem.IsDown = false
	creem.Change("ch_1", "status", "completed")
	if page := thankYou(); !strings.Contains(page, "Scritto is yours") || strings.Contains(page, `http-equiv="refresh"`) {
		t.Error("the page still waits")
	}
}

func TestTheThankYouPageShowsTheKeyForOneDay(t *testing.T) {
	client, creem := newShop(t)
	buyLicence(t, creem, client, "ch_1", "prod_scritto")

	client.Travel(25 * time.Hour).Get("/buy/thank-you?checkout_id=ch_1").AssertOK().
		AssertSee("Your key is with your licence").AssertDontSee(tests.KeyOf("ch_1")).AssertDontSee(annasEmail)
}

func TestAnUnknownCheckoutIsNotFound(t *testing.T) {
	client, _ := newShop(t)

	client.Get("/buy/thank-you?checkout_id=ch_other").AssertNotFound()
	client.Get("/buy/thank-you").AssertNotFound()
}

func TestAPaidCheckoutThatCannotBeSavedMakesCreemTryAgain(t *testing.T) {
	client, creem := newShop(t)
	creem.SendCompleted(creem.Pay("ch_1", "prod_other", annasEmail, 2400, nil)).AssertServerError()
	creem.SendCompleted(creem.Pay("ch_2", "prod_renewal", annasEmail, 2400, map[string]any{"licence_id": "7"})).AssertServerError()
	creem.SendCompleted(creem.Pay("ch_3", "prod_renewal", annasEmail, 2400, nil)).AssertServerError()

	client.AssertDatabaseEmpty("purchases")
}

func TestAWebhookWithoutCreemsSignatureIsRefused(t *testing.T) {
	client, _ := newShop(t)
	body := []byte(`{"eventType":"checkout.completed"}`)

	client.PostBody("/webhooks/creem", "application/json", body).AssertUnauthorized()
	client.WithHeader("creem-signature", "made-up").PostBody("/webhooks/creem", "application/json", body).AssertUnauthorized()
}

func TestOtherWebhooksAreAcceptedAndIgnored(t *testing.T) {
	client, creem := newShop(t)
	buyLicence(t, creem, client, "ch_1", "prod_scritto")

	creem.SendWebhook("dispute.created", map[string]any{"id": "dis_1", "order": "ord_ch_1"}).AssertOK()

	if findLicence(t, client, tests.KeyOf("ch_1")).Terms().RefundedAt != nil {
		t.Error("a dispute turned the licence off")
	}
}

func TestCreemMaySendOnlyIdsAndMilliseconds(t *testing.T) {
	client, creem := newShop(t)
	creem.Pay("ch_1", "prod_scritto", annasEmail, 2400, nil)
	creem.Change("ch_1", "product", "prod_scritto")
	creem.Change("ch_1", "order", map[string]any{"id": "ord_1", "amount_paid": 2400, "currency": "USD", "created_at": buyingDay.UnixMilli()})

	creem.SendCompleted("ch_1").AssertOK()
	assertUpdatesUntil(t, client, "2027-12-28")
}

func TestAnotherYearStartsWhenTheCurrentOneEndsOrOnTheDayItIsBought(t *testing.T) {
	client, creem := newShop(t)
	licence := buyLicence(t, creem, client, "ch_1", "prod_scritto")

	client.TravelTo(buyingDay.AddDate(0, 3, 0))
	buyExtra(t, creem, "ch_2", "prod_renewal")
	assertUpdatesUntil(t, client, "2028-12-28")
	creem.SendCompleted("ch_2").AssertOK()
	assertUpdatesUntil(t, client, "2028-12-28")

	client.TravelTo(time.Date(2029, 3, 1, 12, 0, 0, 0, time.UTC))
	buyExtra(t, creem, "ch_3", "prod_renewal")
	assertUpdatesUntil(t, client, "2030-03-01")

	after := findLicence(t, client, licence.LicenceKey)
	client.AssertDatabaseCount("licences", 1)
	if after.ID != licence.ID || len(after.Purchases) != 3 {
		t.Errorf("the licence became %+v", after)
	}
}

func TestMovingToLifetimeKeepsTheLicenceAndItsComputers(t *testing.T) {
	client, creem := newShop(t)
	buyLicence(t, creem, client, "ch_1", "prod_scritto")
	activate(client, tests.KeyOf("ch_1"), "MacBook").AssertOK()

	buyExtra(t, creem, "ch_2", "prod_upgrade")

	assertUpdatesUntil(t, client, "")
	client.AssertDatabaseCount("licences", 1).AssertDatabaseCount("activated_computers", 1)
}

func TestARefundTurnsTheLicenceOffAndFreesItsComputers(t *testing.T) {
	client, creem := newShop(t)
	buyLicence(t, creem, client, "ch_1", "prod_scritto")
	key := tests.KeyOf("ch_1")
	activate(client, key, "MacBook").AssertOK()
	activate(client, key, "Linux").AssertOK()

	for range 2 {
		creem.SendRefund("ch_1", 0).AssertOK()
	}

	if findLicence(t, client, key).Terms().RefundedAt == nil || creem.ActiveComputers(key) != 0 {
		t.Error("the licence still works")
	}
	client.AssertDatabaseEmpty("activated_computers")
	activate(client, key, "MacBook").AssertForbidden().AssertJSONPath("reason", "refunded")
}

func TestARefundIsFinishedLaterWhenCreemWasDown(t *testing.T) {
	client, creem := newShop(t)
	buyLicence(t, creem, client, "ch_1", "prod_scritto")
	activate(client, tests.KeyOf("ch_1"), "MacBook").AssertOK()

	creem.IsDown = true
	creem.SendRefund("ch_1", 0).AssertServerError()
	refresh(client, tests.KeyOf("ch_1"), "MacBook").AssertForbidden()
	client.AssertDatabaseCount("activated_computers", 1)

	creem.IsDown = false
	creem.SendRefund("ch_1", 0).AssertOK()
	client.AssertDatabaseEmpty("activated_computers")
}

func TestARefundThatArrivesBeforeThePurchaseIsAskedForAgain(t *testing.T) {
	client, creem := newShop(t)
	creem.Pay("ch_1", "prod_scritto", annasEmail, 2400, nil)

	creem.SendRefund("ch_1", 0).AssertStatus(409)
	creem.SendCompleted("ch_1").AssertOK()
	creem.SendRefund("ch_1", 0).AssertOK()

	if findLicence(t, client, tests.KeyOf("ch_1")).Terms().RefundedAt == nil {
		t.Error("the licence wasn't refunded")
	}
}

func TestAPartialRefundChangesNothing(t *testing.T) {
	client, creem := newShop(t)
	buyLicence(t, creem, client, "ch_1", "prod_scritto")

	creem.SendRefund("ch_1", 1000).AssertOK()

	client.AssertDatabaseHas("purchases", db.Values{"refunded_at": nil})
}

func TestARefundOfAnExtraPutsTheLicenceBack(t *testing.T) {
	type extra struct {
		checkoutID, productID string
		monthsLater           int
	}
	year := func(id string, monthsLater int) extra { return extra{id, "prod_renewal", monthsLater} }
	upgrade := func(id string, monthsLater int) extra { return extra{id, "prod_upgrade", monthsLater} }
	for name, testCase := range map[string]struct {
		bought   []extra
		refunded []string
		expected string
	}{
		"a year":                               {[]extra{year("ch_2", 1)}, []string{"ch_2"}, "2027-12-28"},
		"the move to Lifetime":                 {[]extra{upgrade("ch_2", 1)}, []string{"ch_2"}, "2027-12-28"},
		"a year before the move to Lifetime":   {[]extra{year("ch_2", 1), upgrade("ch_3", 2)}, []string{"ch_2"}, ""},
		"the move to Lifetime after a year":    {[]extra{year("ch_2", 1), upgrade("ch_3", 2)}, []string{"ch_3"}, "2028-12-28"},
		"both":                                 {[]extra{year("ch_2", 1), upgrade("ch_3", 2)}, []string{"ch_3", "ch_2"}, "2027-12-28"},
		"the first of two years":               {[]extra{year("ch_2", 1), year("ch_3", 2)}, []string{"ch_2"}, "2028-12-28"},
		"the first of two years, bought late":  {[]extra{year("ch_2", 14), year("ch_3", 15)}, []string{"ch_2"}, "2029-03-28"},
		"the second of two years, bought late": {[]extra{year("ch_2", 14), year("ch_3", 15)}, []string{"ch_3"}, "2029-02-28"},
	} {
		t.Run(name, func(t *testing.T) {
			client, creem := newShop(t)
			buyLicence(t, creem, client, "ch_1", "prod_scritto")
			for _, extra := range testCase.bought {
				client.TravelTo(buyingDay.AddDate(0, extra.monthsLater, 0))
				buyExtra(t, creem, extra.checkoutID, extra.productID)
			}
			for _, checkoutID := range testCase.refunded {
				creem.SendRefund(checkoutID, 0).AssertOK()
			}
			assertUpdatesUntil(t, client, testCase.expected)
			if findLicence(t, client, tests.KeyOf("ch_1")).Terms().RefundedAt != nil {
				t.Error("the licence itself is refunded")
			}
		})
	}
}

func TestTheOwnerCanBuyAnotherYearOrLifetime(t *testing.T) {
	for address, productID := range map[string]string{"/licences/1/renew": "prod_renewal", "/licences/1/upgrade": "prod_upgrade"} {
		client, creem := newShop(t)
		buyLicence(t, creem, client, "ch_1", "prod_scritto")

		signedIn(client, annasEmail).WithoutRedirects().Post(address, nil).AssertRedirect("https://checkout.creem.test/ch_new")

		creem.AssertSent(func(request *httpclienttest.Request) bool {
			metadata, _ := request.Data()["metadata"].(map[string]any)
			return request.Data()["product_id"] == productID && metadata["licence_id"] == "1"
		})
	}
}

func TestNobodyElseCanExtendALicence(t *testing.T) {
	client, creem := newShop(t)
	buyLicence(t, creem, client, "ch_1", "prod_scritto")

	client.WithoutRedirects().Post("/licences/1/renew", nil).AssertRedirect("/sign-in")
	stranger := signedIn(client, "ben@example.com")
	stranger.Post("/licences/1/renew", nil).AssertNotFound()
	stranger.Post("/licences/1/upgrade", nil).AssertNotFound()
	creem.AssertNothingSent()

	buyExtra(t, creem, "ch_2", "prod_renewal")
	stranger.Get("/licences/extended?checkout_id=ch_2").AssertNotFound()
}

func TestLifetimeAndRefundedLicencesCannotBeExtended(t *testing.T) {
	client, creem := newShop(t)
	buyLicence(t, creem, client, "ch_1", "prod_lifetime")
	buyLicence(t, creem, client, "ch_2", "prod_scritto")
	creem.SendRefund("ch_2", 0).AssertOK()
	anna := signedIn(client, annasEmail)

	for id := 1; id <= 2; id++ {
		anna.Post("/licences/"+strconv.Itoa(id)+"/renew", nil).AssertForbidden()
		anna.Post("/licences/"+strconv.Itoa(id)+"/upgrade", nil).AssertForbidden()
	}
}

func TestComingBackFromAnExtraSavesItAndSaysSo(t *testing.T) {
	client, creem := newShop(t)
	buyLicence(t, creem, client, "ch_1", "prod_scritto")
	anna := signedIn(client, annasEmail)
	creem.Pay("ch_2", "prod_renewal", annasEmail, 2400, map[string]any{"licence_id": "1"})
	creem.Change("ch_2", "status", "processing")

	anna.Get("/licences/extended?checkout_id=ch_2").AssertRedirect("/licences").AssertSee("still confirming your payment")
	assertUpdatesUntil(t, client, "2027-12-28")

	creem.Change("ch_2", "status", "completed")
	anna.Get("/licences/extended?checkout_id=ch_2").AssertRedirect("/licences").AssertSee("You have updates until 28 December 2028")

	creem.Pay("ch_3", "prod_upgrade", annasEmail, 2500, map[string]any{"licence_id": "1"})
	anna.Get("/licences/extended?checkout_id=ch_3").AssertRedirect("/licences").
		AssertSee("Your licence is now Lifetime").AssertSee("Your $25 payment went through")
}
