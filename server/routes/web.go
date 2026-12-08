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
	"app/handlers/featurerequests"
	"app/handlers/featurerequestvotes"
	"app/handlers/licencespage"
	"app/handlers/pages"
	"app/handlers/searchengines"
	"app/handlers/signins"
	"app/handlers/support"
)

func Web(route *routing.Router, cfg *config.Config) {
	site := cfg.App.URL
	route.Get("/", pages.Home).Name("home").WithHead(searchengines.HomePage(site,
		"Scritto is an email client for Mac and Linux that brings mail, to-dos, notes, calendar and GitHub, Jira and Linear issues into one place. Works offline. 49 EUR once."))
	route.Get("/features", page("features")).Name("features").WithHead(searchengines.PublicPage(site, "/features",
		"See how Scritto links every email to its to-dos, notes, events and issues, opens on a calm Today page, and keeps your whole mail archive searchable offline."))
	route.Get("/pricing", page("pricing")).Name("pricing").WithHead(searchengines.PublicPage(site, "/pricing",
		"Scritto costs 49 EUR once, with no subscription. One licence for Mac and Linux, every account and integration included. Try it free for 7 days."))
	route.Get("/download", pages.Download).Name("download").WithHead(searchengines.PublicPage(site, "/download",
		"Download Scritto for Mac or Linux and try it free for 7 days. Add Gmail, iCloud, Fastmail, Outlook or any IMAP account in a minute."))
	route.Get("/terms", page("terms")).Name("terms").WithHead(searchengines.PublicPage(site, "/terms",
		"The terms for buying and using Scritto: the licence, the 7-day trial, refunds and your data."))
	route.Get("/privacy", page("privacy")).Name("privacy").WithHead(searchengines.PublicPage(site, "/privacy",
		"Your mail and work stay on your computer. What scritto.app receives when you buy, sign in or write to us, and who helps us run it."))
	route.Get("/support", support.Show).Name("support").WithHead(searchengines.PublicPage(site, "/support",
		"Get help with Scritto: write to us, or find answers on licences, accounts and downloads."))
	route.Post("/support", support.Send).Middleware(middleware.ThrottlePerHour(10))
	route.Get("/sitemap.xml", searchengines.Sitemap)
	route.Get("/robots.txt", searchengines.Robots)

	hidden := route.WithHead(head.Head{Robots: "noindex"})
	hidden.Get("/download/{platform}", pages.DownloadStarted).Name("download.started")

	hidden.Get("/buy", buying.Start).Name("buy")
	hidden.Get("/buy/thank-you", buying.ThankYou).Name("buy.thank-you")

	hidden.Get("/sign-in", signins.Create).Name("login")
	hidden.Post("/sign-in", signins.Store).Middleware(middleware.ThrottlePerMinute(10))
	hidden.Get("/sign-in/check-your-email", signins.CheckYourEmail).Name("sign-in.sent")
	hidden.Get("/sign-in/link", signins.Accept).Name("sign-in.link")

	hidden.Middleware(auth.Authenticate{}).Group(func(route *routing.Router) {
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
