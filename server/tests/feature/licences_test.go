package feature_test

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"app/database/factories"
	"app/models"
	"app/tests"
)

func paidCheckout(buyer models.User) map[string]any {
	return map[string]any{
		"id":       "ch_1",
		"status":   "completed",
		"metadata": map[string]string{"user_id": strconv.FormatInt(buyer.ID, 10)},
		"license_keys": []map[string]any{
			{"id": "lk_1", "key": "ABCDE-FGHIJ-KLMNO-PQRST-UVWXY", "status": "inactive", "activation_limit": 3},
		},
	}
}

func createLicence(t *testing.T, client *laraveltest.Client, owner models.User) models.Licence {
	limit := int64(3)
	licence := models.Licence{
		UserID: owner.ID, CreemLicenceID: "lk_1", LicenceKey: "ABCDE-FGHIJ-KLMNO-PQRST-UVWXY",
		CreemCheckoutID: "ch_1", ComputerLimit: &limit,
	}
	if err := model.Create(client.Context(), &licence); err != nil {
		t.Fatal(err)
	}
	return licence
}

func TestBuyingStartsACreemCheckoutForTheUser(t *testing.T) {
	client := tests.New(t)
	creem := httpclienttest.New(client).
		Respond("creem.test/v1/checkouts", httpclienttest.JSON(map[string]string{"checkout_url": "https://checkout.creem.test/ch_1"}))
	buyer := client.Create(factories.User)

	client.ActingAs(&buyer).Get("/buy").AssertRedirect("https://checkout.creem.test/ch_1")

	creem.AssertSent(func(request *httpclienttest.Request) bool {
		body := request.Data()
		return request.HasHeader("x-api-key", "creem-test-key") &&
			body["product_id"] == "prod_scritto" &&
			body["metadata"].(map[string]any)["user_id"] == strconv.FormatInt(buyer.ID, 10)
	})
}

func TestComingBackFromCreemShowsTheNewLicence(t *testing.T) {
	client := tests.New(t)
	buyer := client.Create(factories.User)
	httpclienttest.New(client).Respond("creem.test/v1/checkouts?checkout_id=ch_1", httpclienttest.JSON(paidCheckout(buyer)))

	client.ActingAs(&buyer).Get("/buy/thank-you?checkout_id=ch_1").
		AssertRedirect("/account").
		AssertSee("Thank you for buying Scritto").
		AssertSee("ABCDE-FGHIJ-KLMNO-PQRST-UVWXY").
		AssertSee("0 of 3 computers")
}

func TestCreemsSignedWebhookSavesTheLicenceOnce(t *testing.T) {
	client := tests.New(t)
	buyer := client.Create(factories.User)
	event := []byte(`{"eventType":"checkout.completed","object":{"id":"ch_1","status":"completed","metadata":{"user_id":"` +
		strconv.FormatInt(buyer.ID, 10) + `"},"license_keys":[{"id":"lk_1","key":"ABCDE-FGHIJ-KLMNO-PQRST-UVWXY","activation_limit":3}]}}`)
	signature := hmac.New(sha256.New, []byte("webhook-secret"))
	signature.Write(event)
	signed := client.WithHeader("creem-signature", hex.EncodeToString(signature.Sum(nil)))

	signed.PostBody("/webhooks/creem", "application/json", event).AssertOK()
	signed.PostBody("/webhooks/creem", "application/json", event).AssertOK()

	client.AssertDatabaseCount("licences", 1)
	client.AssertDatabaseHas("licences", db.Values{"user_id": buyer.ID, "licence_key": "ABCDE-FGHIJ-KLMNO-PQRST-UVWXY"})
}

func TestAWebhookWithoutCreemsSignatureIsRefused(t *testing.T) {
	client := tests.New(t)

	client.WithHeader("creem-signature", "made-up").
		PostBody("/webhooks/creem", "application/json", []byte(`{"eventType":"checkout.completed"}`)).
		AssertUnauthorized()
}

func TestRemovingAComputerDeactivatesItOnCreem(t *testing.T) {
	client := tests.New(t)
	creem := httpclienttest.New(client)
	owner := client.Create(factories.User)
	licence := createLicence(t, client, owner)
	computer := models.ActivatedComputer{LicenceID: licence.ID, CreemInstanceID: "ins_1", ComputerName: "Anna's MacBook"}
	if err := model.Create(client.Context(), &computer); err != nil {
		t.Fatal(err)
	}

	client.ActingAs(&owner).From("/account").Delete("/computers/" + strconv.FormatInt(computer.ID, 10)).
		AssertRedirect("/account").
		AssertSee("Anna&#39;s MacBook no longer uses this licence.")

	client.AssertModelMissing(&computer)
	creem.AssertSent(func(request *httpclienttest.Request) bool {
		return request.URL == "https://creem.test/v1/licenses/deactivate" && request.Data()["instance_id"] == "ins_1"
	})
}

func TestPeopleCannotRemoveSomeoneElsesComputer(t *testing.T) {
	client := tests.New(t)
	creem := httpclienttest.New(client)
	owner := client.Create(factories.User)
	stranger := client.Create(factories.User)
	licence := createLicence(t, client, owner)
	computer := models.ActivatedComputer{LicenceID: licence.ID, CreemInstanceID: "ins_1", ComputerName: "Anna's MacBook"}
	if err := model.Create(client.Context(), &computer); err != nil {
		t.Fatal(err)
	}

	client.ActingAs(&stranger).Delete("/computers/" + strconv.FormatInt(computer.ID, 10)).AssertNotFound()

	client.AssertModelExists(&computer)
	creem.AssertNothingSent()
}
