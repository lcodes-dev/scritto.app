package feature_test

import (
	"testing"

	"go.laravel.com/laraveltest"

	"app/tests"
)

func TestTheKeyPairCommandPrintsBothHalves(t *testing.T) {
	tests.New(t).Command("licence:new-key").AssertSuccessful().
		AssertOutputContains("LICENCE_SIGNING_KEY=").
		AssertOutputContains("The public key, for release builds of the app:")
}

func TestALicenceCanBeSignedByHand(t *testing.T) {
	client := tests.New(t)

	client.Command(`licence:sign "Ben Rossi"`).AssertSuccessful().AssertOutputContains("eyJmb3IiOiJCZW4gUm9zc2kifQ.")
	client.Command(`licence:sign --updates-until=2027-12-28 "Ben Rossi"`).AssertSuccessful().
		AssertOutputContains("eyJmb3IiOiJCZW4gUm9zc2kiLCJ1cGRhdGVzX3VudGlsIjoxODMwMDM4Mzk5fQ.")
	client.Command(`licence:sign --updates-until=soon "Ben Rossi"`).AssertFailed()
	client.Command("licence:sign").AssertFailed()
}

func TestProductionNeedsItsSettingsOnlyOnceItSells(t *testing.T) {
	settings := map[string]string{"APP_ENV": "production", "APP_KEY": "base64:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="}
	for _, name := range []string{"CREEM_API_KEY", "CREEM_WEBHOOK_SECRET", "CREEM_PRODUCT_ID", "CREEM_LIFETIME_PRODUCT_ID", "CREEM_RENEWAL_PRODUCT_ID", "CREEM_UPGRADE_PRODUCT_ID", "LICENCE_SIGNING_KEY"} {
		settings[name] = ""
	}
	settings["COMING_SOON"] = "true"
	tests.New(t, laraveltest.Env(settings)).Get("/up").AssertOK()
}
