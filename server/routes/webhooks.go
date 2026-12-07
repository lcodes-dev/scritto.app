package routes

import (
	"go.laravel.com/config"
	"go.laravel.com/routing"

	"app/handlers/creemwebhooks"
)

func Webhooks(route *routing.Router, cfg *config.Config) {
	route.Post("/webhooks/creem", creemwebhooks.Store)
}
