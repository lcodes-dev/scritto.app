package feature_test

import (
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/licencecodes"
	"app/models"
	"app/tests"
)

func TestAComputerGetsASevenDayTrialCode(t *testing.T) {
	client := tests.New(t)

	response := client.PostJSON("/api/start-trial", map[string]string{"computer": "computer-1"}).AssertOK()

	trial, err := model.Query[models.Trial]().WhereEq("computer", "computer-1").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	expectedCode, _ := licencecodes.Make(testSigningKey, licencecodes.Grant{For: "trial", Computer: "computer-1", Until: trial.CreatedAt.Add(7 * 24 * time.Hour).Unix()})
	response.AssertJSONPath("code", expectedCode)
}

func TestAskingAgainGivesTheSameTrialNotANewOne(t *testing.T) {
	client := tests.New(t)
	started := models.Trial{Computer: "computer-1", CreatedAt: time.Now().Add(-6 * 24 * time.Hour)}
	if err := model.Create(client.Context(), &started); err != nil {
		t.Fatal(err)
	}
	expectedCode, _ := licencecodes.Make(testSigningKey, licencecodes.Grant{For: "trial", Computer: "computer-1", Until: started.EndsAt().Unix()})

	client.PostJSON("/api/start-trial", map[string]string{"computer": "computer-1"}).AssertOK().AssertJSONPath("code", expectedCode)
	client.AssertDatabaseCount("trials", 1)
}

func TestATrialNeedsAComputer(t *testing.T) {
	client := tests.New(t)

	client.PostJSON("/api/start-trial", map[string]string{"computer": " "}).AssertBadRequest()
	client.AssertDatabaseMissing("trials", db.Values{"computer": ""})
}
