package feature_test

import (
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"app/database/factories"
	"app/models"
	"app/tests"
)

const annasEmail = "anna@example.com"

var buyingDay = time.Date(2026, 12, 28, 9, 30, 0, 0, time.UTC)

// newShop is a site on buyingDay, with a fake Creem behind it.
func newShop(t *testing.T) (*laraveltest.Client, *tests.FakeCreem) {
	client := tests.New(t).TravelTo(buyingDay)
	return client, tests.NewFakeCreem(t, client)
}

// buyLicence pays for a new licence and returns it.
func buyLicence(t *testing.T, creem *tests.FakeCreem, client *laraveltest.Client, checkoutID, productID string) models.Licence {
	t.Helper()
	cents := 2400
	if productID == "prod_lifetime" {
		cents = 4900
	}
	creem.SendCompleted(creem.Pay(checkoutID, productID, annasEmail, cents, nil)).AssertOK()
	return findLicence(t, client, tests.KeyOf(checkoutID))
}

// buyExtra pays for another year or the move to Lifetime, for licence 1.
func buyExtra(t *testing.T, creem *tests.FakeCreem, checkoutID, productID string) {
	t.Helper()
	cents := 2400
	if productID == "prod_upgrade" {
		cents = 2500
	}
	creem.SendCompleted(creem.Pay(checkoutID, productID, annasEmail, cents, map[string]any{"licence_id": "1"})).AssertOK()
}

func findLicence(t *testing.T, client *laraveltest.Client, key string) models.Licence {
	t.Helper()
	licence, err := model.Query[models.Licence]().WhereEq("licence_key", key).With("purchases", "activated_computers").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	return licence
}

// assertUpdatesUntil checks licence 1, whose updates end on the day, or never for "".
func assertUpdatesUntil(t *testing.T, client *laraveltest.Client, day string) {
	t.Helper()
	terms := findLicence(t, client, tests.KeyOf("ch_1")).Terms()
	if terms.IsLifetime != (day == "") {
		t.Errorf("lifetime is %v", terms.IsLifetime)
	}
	if got := terms.UpdatesUntil.Format(time.DateOnly); day != "" && got != day {
		t.Errorf("updates end on %s, not %s", got, day)
	}
}

func signedIn(client *laraveltest.Client, email string) *laraveltest.Client {
	user := client.Create(factories.User, func(user *models.User) { user.Email = email })
	return client.ActingAs(&user)
}

func activate(client *laraveltest.Client, key, computer string) *webtest.Response {
	return client.PostJSON("/api/activate-licence", map[string]string{"key": key, "instance_name": "Anna's " + computer, "computer": computer})
}

func refresh(client *laraveltest.Client, key, computer string) *webtest.Response {
	return client.PostJSON("/api/refresh-licence", map[string]string{"key": key, "computer": computer})
}

// grantIn reads the signed half of the code in an answer. The signature has tests of its own.
func grantIn(t *testing.T, response *webtest.Response) map[string]any {
	t.Helper()
	response.AssertOK()
	var answer struct{ Code string }
	if err := json.Unmarshal([]byte(response.Body), &answer); err != nil {
		t.Fatal(err)
	}
	text, _, _ := strings.Cut(answer.Code, ".")
	signed, err := base64.RawURLEncoding.DecodeString(text)
	if err != nil {
		t.Fatal(err)
	}
	var grant map[string]any
	if err := json.Unmarshal(signed, &grant); err != nil {
		t.Fatal(err)
	}
	return grant
}
