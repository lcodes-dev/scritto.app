package routes

import (
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/head"
	"go.laravel.com/middleware"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/handlers/buying"
	"app/handlers/computers"
	"app/handlers/extending"
	"app/handlers/featurerequests"
	"app/handlers/featurerequestvotes"
	"app/handlers/licencespage"
	"app/handlers/pages"
	"app/handlers/searchengines"
	"app/handlers/signins"
	"app/handlers/support"
	"app/handlers/themechoices"
)

func Web(route *routing.Router, cfg *config.Config) {
	site := cfg.App.URL
	route.Get("/", pages.Home).Name("home")
	route.Get("/features", page("features")).Name("features").WithHead(searchengines.PublicPage(site, "/features",
		"A day in Scritto: everything that needs you in one list, an inbox with only people in it, a week with your to-dos in it, and search that works offline."))
	route.Get("/terms", page("terms")).Name("terms").WithHead(searchengines.PublicPage(site, "/terms",
		"The terms for Scritto: the open source code, the ready-made app, the 7-day trial and refunds."))
	route.Get("/privacy", page("privacy")).Name("privacy").WithHead(searchengines.PublicPage(site, "/privacy",
		"Your mail stays on your computer. What scritto.app receives when you buy, sign in or write to me, and who helps me run it."))
	route.Post("/theme", themechoices.Store).Name("theme")
	route.Get("/sitemap.xml", searchengines.Sitemap)
	route.Get("/robots.txt", searchengines.Robots)

	launched := route.Middleware(web.MiddlewareFunc(pages.HomeUntilLaunch))
	launched.Get("/pricing", page("pricing")).Name("pricing").WithHead(searchengines.PublicPage(site, "/pricing",
		"Scritto costs $24 once with a year of updates, or $49 once with every update. No subscription. Or build it yourself from source, for free."))
	launched.Get("/download", pages.Download).Name("download").WithHead(searchengines.PublicPage(site, "/download",
		"Download Scritto for Mac or Linux and try it free for 7 days, or build it from source. Works with Gmail, iCloud, Fastmail, Outlook and any IMAP account."))
	launched.Get("/support", support.Show).Name("support").WithHead(searchengines.PublicPage(site, "/support",
		"Get help with Scritto: quick answers about keys, computers and refunds, or write to the person who makes it."))
	launched.Post("/support", support.Send).Middleware(middleware.ThrottlePerHour(10))

	hidden := launched.WithHead(head.Head{Robots: "noindex"})
	hidden.Get("/download/{platform}", pages.DownloadStarted).Name("download.started")

	buyingLimit := middleware.ThrottlePerMinute(10).WithBucket("buy")
	hidden.Get("/buy", buying.StartStandard).Name("buy").Middleware(buyingLimit)
	hidden.Get("/buy/lifetime", buying.StartLifetime).Name("buy.lifetime").Middleware(buyingLimit)
	hidden.Get("/buy/thank-you", buying.ThankYou).Name("buy.thank-you").Middleware(middleware.ThrottlePerMinute(30).WithBucket("thank-you"))

	hidden.Get("/sign-in", signins.Create).Name("login")
	hidden.Post("/sign-in", signins.Store).Middleware(middleware.ThrottlePerMinute(10).WithBucket("sign-in"))
	hidden.Get("/sign-in/check-your-email", signins.CheckYourEmail).Name("sign-in.sent")
	hidden.Get("/sign-in/link", signins.Open).Name("sign-in.link")
	hidden.Post("/sign-in/link", signins.Accept)

	hidden.Middleware(auth.Authenticate{}).Group(func(route *routing.Router) {
		route.Get("/licences", licencespage.Show).Name("licences")
		route.Get("/licences/extended", extending.Finish).Name("licences.extended")
		route.Post("/licences/{licence}/renew", extending.StartRenewal).Name("licences.renew").Middleware(buyingLimit)
		route.Post("/licences/{licence}/upgrade", extending.StartUpgrade).Name("licences.upgrade").Middleware(buyingLimit)
		route.Get("/purchases/{purchase}/receipt", licencespage.Receipt).Name("receipt")
		route.Delete("/computers/{computer}", computers.Destroy).Name("computers.destroy")
		route.Get("/feature-requests", featurerequests.Index).Name("feature-requests")
		route.Get("/feature-requests/new", featurerequests.New).Name("feature-requests.new")
		route.Get("/feature-requests/similar", featurerequests.Similar).Name("feature-requests.similar")
		route.Post("/feature-requests", featurerequests.Store).Middleware(middleware.ThrottlePerHour(20).WithBucket("feature-requests"))
		route.Post("/feature-requests/{featureRequest}/vote", featurerequestvotes.Store).Name("feature-requests.vote")
		route.Delete("/feature-requests/{featureRequest}/vote", featurerequestvotes.Destroy)
		route.Post("/sign-out", signins.Destroy).Name("sign-out")
	})

	route.Fallback(pages.NotFound)
}

func page(view string) func(*web.Request) *web.Response {
	return func(*web.Request) *web.Response { return web.View(view, nil) }
}
