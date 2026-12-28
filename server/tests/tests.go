package tests

import (
	"testing"

	"go.laravel.com/laraveltest"

	"app/bootstrap"
)

func New(t testing.TB, with ...laraveltest.Option) *laraveltest.Client {
	with = append([]laraveltest.Option{
		laraveltest.Env(map[string]string{
			"APP_NAME":                  "Scritto",
			"APP_ENV":                   "testing",
			"APP_DEBUG":                 "true",
			"DATABASE_URL":              "sqlite:storage/scritto.sqlite",
			"CACHE_STORE":               "memory",
			"SESSION_DRIVER":            "memory",
			"QUEUE_CONNECTION":          "sync",
			"MAIL_MAILER":               "log",
			"OTEL_SDK_DISABLED":         "true",
			"CREEM_API_ADDRESS":         "https://creem.test",
			"CREEM_API_KEY":             "creem-test-key",
			"CREEM_PRODUCT_ID":          "prod_scritto",
			"CREEM_LIFETIME_PRODUCT_ID": "prod_lifetime",
			"CREEM_RENEWAL_PRODUCT_ID":  "prod_renewal",
			"CREEM_UPGRADE_PRODUCT_ID":  "prod_upgrade",
			"CREEM_WEBHOOK_SECRET":      "webhook-secret",
			"LICENCE_SIGNING_KEY":       "BwcHBwcHBwcHBwcHBwcHBwcHBwcHBwcHBwcHBwcHBwc",
		}),
		laraveltest.RefreshDatabase,
	}, with...)

	return laraveltest.New(t, bootstrap.Options(), with...)
}
