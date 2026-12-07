package routes

import (
	"go.laravel.com/config"
	"go.laravel.com/middleware"
	"go.laravel.com/routing"

	"app/handlers/licenceactivations"
	"app/handlers/trials"
)

func API(route *routing.Router, cfg *config.Config) {
	route.Post("/activate-licence", licenceactivations.Store).Middleware(middleware.ThrottlePerMinute(10))
	route.Post("/start-trial", trials.Store).Middleware(middleware.ThrottlePerHour(20))
}
