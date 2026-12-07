package feature_test

import (
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"

	"app/database/factories"
	"app/licencecodes"
	"app/tests"
)

func activatedLicence(computerName string) map[string]any {
	return map[string]any{
		"id": "lk_1", "key": "ABCDE-FGHIJ-KLMNO-PQRST-UVWXY", "status": "active", "activation_limit": 3,
		"instance": []map[string]string{
			{"id": "ins_old", "name": "Old laptop"},
			{"id": "ins_new", "name": computerName},
		},
	}
}

func TestTheAppGetsALicenceCodeForItsKey(t *testing.T) {
	client := tests.New(t)
	httpclienttest.New(client).Respond("creem.test/v1/licenses/activate", httpclienttest.JSON(activatedLicence("Anna's MacBook")))
	expectedCode, _ := licencecodes.Make("BwcHBwcHBwcHBwcHBwcHBwcHBwcHBwcHBwcHBwcHBwc", "ABCDE-FGHIJ-KLMNO-PQRST-UVWXY")

	client.PostJSON("/api/activate-licence", map[string]string{"key": " ABCDE-FGHIJ-KLMNO-PQRST-UVWXY ", "instance_name": "Anna's MacBook"}).
		AssertOK().
		AssertJSONPath("code", expectedCode)
}

func TestActivatingABoughtLicenceListsTheComputerInTheAccount(t *testing.T) {
	client := tests.New(t)
	httpclienttest.New(client).Respond("creem.test/v1/licenses/activate", httpclienttest.JSON(activatedLicence("Anna's MacBook")))
	owner := client.Create(factories.User)
	licence := createLicence(t, client, owner)

	client.PostJSON("/api/activate-licence", map[string]string{"key": "ABCDE-FGHIJ-KLMNO-PQRST-UVWXY", "instance_name": "Anna's MacBook"}).AssertOK()

	client.AssertDatabaseHas("activated_computers", db.Values{"licence_id": licence.ID, "creem_instance_id": "ins_new", "computer_name": "Anna's MacBook"})
}

func TestTheAppIsToldWhyAKeyDoesNotWork(t *testing.T) {
	cases := []struct {
		creemAnswer    httpclienttest.Answer
		expectedStatus int
		expectedText   string
	}{
		{httpclienttest.Status(404), 404, "This licence key isn't right. Please copy it again from your email."},
		{httpclienttest.Status(403), 403, "This licence key is already used on as many computers as it allows. You can free one on scritto.app/account."},
		{httpclienttest.FailedConnection(), 502, "The licence couldn't be checked just now. Please try again later."},
		{httpclienttest.JSON(map[string]any{"id": "lk_1", "status": "disabled"}), 403, "This licence key is no longer active."},
	}
	for _, testCase := range cases {
		client := tests.New(t)
		httpclienttest.New(client).Respond("creem.test/*", testCase.creemAnswer)

		client.PostJSON("/api/activate-licence", map[string]string{"key": "ABCDE"}).
			AssertStatus(testCase.expectedStatus).
			AssertJSONPath("message", testCase.expectedText)
	}
}

func TestAnEmptyKeyIsNotSentToCreem(t *testing.T) {
	client := tests.New(t)
	creem := httpclienttest.New(client)

	client.PostJSON("/api/activate-licence", map[string]string{"key": "  "}).
		AssertBadRequest().
		AssertJSONPath("message", "Type the licence key from your email.")
	creem.AssertNothingSent()
}
