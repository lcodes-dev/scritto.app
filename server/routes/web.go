package routes

import (
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/middleware"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/handlers/buying"
	"app/handlers/computers"
	"app/handlers/featurerequests"
	"app/handlers/featurerequestvotes"
	"app/handlers/licencespage"
	"app/handlers/pages"
	"app/handlers/signins"
	"app/handlers/support"
)

func Web(route *routing.Router, cfg *config.Config) {
	route.Get("/", pages.Home).Name("home")
	route.Get("/features", page("features")).Name("features")
	route.Get("/pricing", page("pricing")).Name("pricing")
	route.Get("/download", pages.Download).Name("download")
	route.Get("/download/{platform}", pages.DownloadStarted).Name("download.started")
	route.Get("/terms", page("terms")).Name("terms")
	route.Get("/privacy", page("privacy")).Name("privacy")
	route.Get("/support", support.Show).Name("support")
	route.Post("/support", support.Send).Middleware(middleware.ThrottlePerHour(10))

	route.Get("/buy", buying.Start).Name("buy")
	route.Get("/buy/thank-you", buying.ThankYou).Name("buy.thank-you")

	route.Get("/sign-in", signins.Create).Name("login")
	route.Post("/sign-in", signins.Store).Middleware(middleware.ThrottlePerMinute(10))
	route.Get("/sign-in/check-your-email", signins.CheckYourEmail).Name("sign-in.sent")
	route.Get("/sign-in/link", signins.Accept).Name("sign-in.link")

	route.Middleware(auth.Authenticate{}).Group(func(route *routing.Router) {
		route.Get("/licences", licencespage.Show).Name("licences")
		route.Get("/licences/{licence}/receipt", licencespage.Receipt).Name("licences.receipt")
		route.Delete("/computers/{computer}", computers.Destroy).Name("computers.destroy")
		route.Get("/feature-requests", featurerequests.Index).Name("feature-requests")
		route.Get("/feature-requests/new", featurerequests.New).Name("feature-requests.new")
		route.Get("/feature-requests/similar", featurerequests.Similar).Name("feature-requests.similar")
		route.Post("/feature-requests", featurerequests.Store)
		route.Post("/feature-requests/{featureRequest}/vote", featurerequestvotes.Store).Name("feature-requests.vote")
		route.Delete("/feature-requests/{featureRequest}/vote", featurerequestvotes.Destroy)
		route.Post("/sign-out", signins.Destroy).Name("sign-out")
	})

	route.Fallback(pages.NotFound)
}

func page(view string) func(*web.Request) *web.Response {
	return func(*web.Request) *web.Response { return web.View(view, nil) }
}
