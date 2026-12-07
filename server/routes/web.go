package routes

import (
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/middleware"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/handlers/account"
	"app/handlers/buying"
	"app/handlers/computers"
	"app/handlers/featurerequests"
	"app/handlers/featurerequestvotes"
	"app/handlers/logins"
	"app/handlers/pages"
	"app/handlers/support"
)

func Web(route *routing.Router, cfg *config.Config) {
	route.Get("/", pages.Home).Name("home")
	route.Get("/download", pages.Download).Name("download")
	route.Get("/support", support.Show).Name("support")
	route.Post("/support", support.Send).Middleware(middleware.ThrottlePerHour(10))

	route.Middleware(auth.RedirectIfAuthenticated{}).Group(func(route *routing.Router) {
		route.Get("/login", logins.Create).Name("login")
		route.Post("/login", logins.Store).Middleware(middleware.ThrottlePerMinute(5))
		route.Get("/login/check-your-email", logins.CheckYourEmail).Name("login.sent")
		route.Get("/login/link", logins.Accept).Name("login.link").Middleware(middleware.ValidateSignature{})
	})

	route.Middleware(auth.Authenticate{}).Group(func(route *routing.Router) {
		route.Get("/account", account.Show).Name("dashboard")
		route.Get("/buy", buying.Start).Name("buy")
		route.Get("/buy/thank-you", buying.ThankYou).Name("buy.thank-you")
		route.Delete("/computers/{computer}", computers.Destroy).Name("computers.destroy")
		route.Get("/feature-requests", featurerequests.Index).Name("feature-requests")
		route.Post("/feature-requests", featurerequests.Store)
		route.Post("/feature-requests/{featureRequest}/vote", featurerequestvotes.Store).Name("feature-requests.vote")
		route.Delete("/feature-requests/{featureRequest}/vote", featurerequestvotes.Destroy)
		route.Post("/logout", logins.Destroy).Name("logout")
	})

	route.Fallback(func(*web.Request) *web.Response {
		return web.Abort(http.StatusNotFound)
	})
}
