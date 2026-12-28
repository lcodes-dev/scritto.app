package feature_test

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"app/database/factories"
	"app/models"
	"app/tests"
)

func paidCheckout() map[string]any {
	return map[string]any{
		"id":       "ch_1",
		"status":   "completed",
		"customer": map[string]any{"id": "cust_1", "email": "Anna@Example.com"},
		"order":    map[string]any{"amount_paid": 4900, "currency": "EUR"},
		"license_keys": []map[string]any{
			{"id": "lk_1", "key": "ABCDE-FGHIJ-KLMNO-PQRST-UVWXY", "status": "inactive", "activation_limit": 3},
		},
	}
}

func createLicence(t *testing.T, client *laraveltest.Client, buyerEmail string) models.Licence {
	limit := int64(3)
	licence := models.Licence{
		BuyerEmail: buyerEmail, CreemLicenceID: "lk_1", LicenceKey: "ABCDE-FGHIJ-KLMNO-PQRST-UVWXY",
		CreemCheckoutID: "ch_1", CreemCustomerID: "cust_1", AmountPaidInCents: 4900, Currency: "EUR", ComputerLimit: &limit,
	}
	if err := model.Create(client.Context(), &licence); err != nil {
		t.Fatal(err)
	}
	return licence
}

func createComputer(t *testing.T, client *laraveltest.Client, licence models.Licence) models.ActivatedComputer {
	computer := models.ActivatedComputer{LicenceID: licence.ID, CreemInstanceID: "ins_1", ComputerName: "Anna's MacBook"}
	if err := model.Create(client.Context(), &computer); err != nil {
		t.Fatal(err)
	}
	return computer
}

func TestBuyingStartsACreemCheckoutWithoutAnAccount(t *testing.T) {
	for address, productID := range map[string]string{"/buy": "prod_scritto", "/buy/lifetime": "prod_lifetime"} {
		client := tests.New(t)
		creem := httpclienttest.New(client).
			Respond("creem.test/v1/checkouts", httpclienttest.JSON(map[string]string{"checkout_url": "https://checkout.creem.test/ch_1"}))

		client.WithoutRedirects().Get(address).AssertRedirect("https://checkout.creem.test/ch_1")

		creem.AssertSent(func(request *httpclienttest.Request) bool {
			return request.HasHeader("x-api-key", "creem-test-key") &&
				request.Data()["product_id"] == productID &&
				strings.HasSuffix(request.Data()["success_url"].(string), "/buy/thank-you")
		})
	}
}

func TestComingBackFromCreemShowsTheLicenceCode(t *testing.T) {
	client := tests.New(t)
	httpclienttest.New(client).Respond("creem.test/v1/checkouts?checkout_id=ch_1", httpclienttest.JSON(paidCheckout()))

	client.Get("/buy/thank-you?checkout_id=ch_1").AssertOK().
		AssertSee("Scritto is yours.").
		AssertSee("ABCDE-FGHIJ-KLMNO-PQRST-UVWXY").
		AssertSee("49 EUR, one payment")
	client.AssertDatabaseHas("licences", db.Values{"buyer_email": "anna@example.com", "amount_paid_in_cents": 4900})
}

func TestAnUnfinishedCheckoutShowsNoCodeYet(t *testing.T) {
	client := tests.New(t)
	checkout := paidCheckout()
	checkout["status"] = "pending"
	httpclienttest.New(client).Respond("creem.test/v1/checkouts?checkout_id=ch_1", httpclienttest.JSON(checkout))

	client.Get("/buy/thank-you?checkout_id=ch_1").AssertOK().
		AssertSee("still confirming the payment").
		AssertDontSee("ABCDE-FGHIJ-KLMNO-PQRST-UVWXY")
	client.AssertDatabaseEmpty("licences")
}

func TestCreemsSignedWebhookSavesTheLicenceOnce(t *testing.T) {
	client := tests.New(t)
	event := []byte(`{"eventType":"checkout.completed","object":{"id":"ch_1","status":"completed",` +
		`"customer":{"id":"cust_1","email":"anna@example.com"},"order":{"amount_paid":4900,"currency":"EUR"},` +
		`"license_keys":[{"id":"lk_1","key":"ABCDE-FGHIJ-KLMNO-PQRST-UVWXY","activation_limit":3}]}}`)
	signature := hmac.New(sha256.New, []byte("webhook-secret"))
	signature.Write(event)
	signed := client.WithHeader("creem-signature", hex.EncodeToString(signature.Sum(nil)))

	signed.PostBody("/webhooks/creem", "application/json", event).AssertOK()
	signed.PostBody("/webhooks/creem", "application/json", event).AssertOK()

	client.AssertDatabaseCount("licences", 1)
	client.AssertDatabaseHas("licences", db.Values{"buyer_email": "anna@example.com", "licence_key": "ABCDE-FGHIJ-KLMNO-PQRST-UVWXY"})
}

func TestAWebhookWithoutCreemsSignatureIsRefused(t *testing.T) {
	client := tests.New(t)

	client.WithHeader("creem-signature", "made-up").
		PostBody("/webhooks/creem", "application/json", []byte(`{"eventType":"checkout.completed"}`)).
		AssertUnauthorized()
}

func TestTheLicencesPageShowsTheLicencesBoughtWithTheEmail(t *testing.T) {
	client := tests.New(t)
	anna := client.Create(factories.User)
	licence := createLicence(t, client, anna.Email)
	createComputer(t, client, licence)

	client.ActingAs(&anna).Get("/licences").AssertOK().
		AssertSee("ABCDE-FGHIJ-KLMNO-PQRST-UVWXY").
		AssertSee("Anna&#39;s MacBook").
		AssertSee("1 of 3 in use").
		AssertSee("2 computers free")
}

func TestTheLicencesPageOffersBuyingWhenTheEmailHasNone(t *testing.T) {
	client := tests.New(t)
	anna := client.Create(factories.User)
	createLicence(t, client, "someone-else@example.com")

	client.ActingAs(&anna).Get("/licences").AssertOK().
		AssertSee("No licence on this email yet").
		AssertDontSee("ABCDE-FGHIJ-KLMNO-PQRST-UVWXY")
}

func TestTheReceiptOpensCreemsCustomerPage(t *testing.T) {
	client := tests.New(t)
	httpclienttest.New(client).Respond("creem.test/v1/customers/billing", httpclienttest.JSON(map[string]string{"customer_portal_link": "https://creem.test/portal/cust_1"}))
	anna := client.Create(factories.User)
	licence := createLicence(t, client, anna.Email)

	client.ActingAs(&anna).WithoutRedirects().Get("/licences/" + strconv.FormatInt(licence.ID, 10) + "/receipt").
		AssertRedirect("https://creem.test/portal/cust_1")
}

func TestDeactivatingAComputerDeactivatesItOnCreem(t *testing.T) {
	client := tests.New(t)
	creem := httpclienttest.New(client)
	anna := client.Create(factories.User)
	computer := createComputer(t, client, createLicence(t, client, anna.Email))

	client.ActingAs(&anna).From("/licences").Delete("/computers/" + strconv.FormatInt(computer.ID, 10)).
		AssertRedirect("/licences").
		AssertSee("Anna&#39;s MacBook no longer uses this licence.")

	client.AssertModelMissing(&computer)
	creem.AssertSent(func(request *httpclienttest.Request) bool {
		return request.URL == "https://creem.test/v1/licenses/deactivate" && request.Data()["instance_id"] == "ins_1"
	})
}

func TestPeopleCannotDeactivateSomeoneElsesComputer(t *testing.T) {
	client := tests.New(t)
	creem := httpclienttest.New(client)
	stranger := client.Create(factories.User)
	computer := createComputer(t, client, createLicence(t, client, "anna@example.com"))

	client.ActingAs(&stranger).Delete("/computers/" + strconv.FormatInt(computer.ID, 10)).AssertNotFound()

	client.AssertModelExists(&computer)
	creem.AssertNothingSent()
}
