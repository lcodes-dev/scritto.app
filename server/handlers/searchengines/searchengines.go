package searchengines

import (
	"maps"
	"strings"

	"go.laravel.com/config"
	"go.laravel.com/head"
	"go.laravel.com/head/jsonld"
	"go.laravel.com/web"

	"app/services"
)

var (
	publicPagePaths             = []string{"/", "/features", "/pricing", "/download", "/support", "/terms", "/privacy"}
	publicPagePathsBeforeLaunch = []string{"/", "/features", "/terms", "/privacy"}
)

func Sitemap(r *web.Request) *web.Response {
	site := config.From(r).App.URL
	paths := publicPagePaths
	if services.From(r).ComingSoon {
		paths = publicPagePathsBeforeLaunch
	}
	var sitemap strings.Builder
	sitemap.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	sitemap.WriteString(`<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">` + "\n")
	for _, path := range paths {
		sitemap.WriteString("<url><loc>" + site + path + "</loc></url>\n")
	}
	sitemap.WriteString("</urlset>\n")
	return web.Text(sitemap.String()).WithHeader("Content-Type", "application/xml; charset=utf-8")
}

func Robots(r *web.Request) *web.Response {
	site := config.From(r).App.URL
	return web.Text("User-agent: *\n" +
		"Disallow: /api/\n" +
		"Disallow: /webhooks/\n" +
		"Disallow: /buy\n" +
		"Disallow: /download/\n" +
		"\n" +
		"Sitemap: " + site + "/sitemap.xml\n")
}

// PublicPage describes a page for search results and link previews. Addresses
// come from APP_URL, so they stay right behind a proxy whatever Host it sends.
func PublicPage(site, path, description string) head.Head {
	return head.Head{
		Description: description,
		Canonical:   head.CanonicalURL(site + path),
		Meta:        map[string]string{"og:url": site + path},
		Images: []head.Image{{
			URL:    site + "/social-card.png",
			Alt:    "Scritto: open source mail, to-dos, notes and calendar.",
			Width:  1200,
			Height: 630,
		}},
	}
}

func HomePage(site string) head.Head {
	return homePage(site,
		"Scritto is an open source desktop app for Mac and Linux. It keeps your mail beside your to-dos, notes, calendar and GitHub, Linear and Jira issues, on your own computer. $24 once, or free from source.",
		map[string]any{
			"downloadUrl": site + "/download",
			"offers": []map[string]any{
				offer("Standard", "24.00", site),
				offer("Lifetime", "49.00", site),
			},
		})
}

func HomePageBeforeLaunch(site string) head.Head {
	return homePage(site,
		"Scritto is an open source desktop app for Mac and Linux. It keeps your mail beside your to-dos, notes, calendar and GitHub, Linear and Jira issues, on your own computer. Build it from source for free.",
		nil)
}

func homePage(site, description string, forSale map[string]any) head.Head {
	page := PublicPage(site, "/", description)
	page.TitleTemplate = "%s"
	app := jsonld.Thing{
		"@type":               "SoftwareApplication",
		"name":                "Scritto",
		"description":         description,
		"url":                 site + "/",
		"image":               site + "/icon.png",
		"applicationCategory": "CommunicationApplication",
		"operatingSystem":     "macOS, Linux",
	}
	maps.Copy(app, forSale)
	page.Schemas = []head.Schema{
		jsonld.WebSite{Name: "Scritto", URL: site + "/"},
		jsonld.Organization{Name: "Scritto", URL: site + "/", Logo: site + "/icon.png"},
		app,
	}
	return page
}

func offer(name, price, site string) map[string]any {
	return map[string]any{
		"@type":         "Offer",
		"name":          name,
		"price":         price,
		"priceCurrency": "USD",
		"url":           site + "/pricing",
	}
}
