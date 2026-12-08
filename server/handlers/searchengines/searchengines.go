package searchengines

import (
	"strings"

	"go.laravel.com/config"
	"go.laravel.com/head"
	"go.laravel.com/head/jsonld"
	"go.laravel.com/web"
)

var publicPagePaths = []string{"/", "/features", "/pricing", "/download", "/support", "/terms", "/privacy"}

func Sitemap(r *web.Request) *web.Response {
	site := config.From(r).App.URL
	var sitemap strings.Builder
	sitemap.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	sitemap.WriteString(`<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">` + "\n")
	for _, path := range publicPagePaths {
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
			Alt:    "Scritto: your mail, tasks and notes, all connected.",
			Width:  1200,
			Height: 630,
		}},
	}
}

func HomePage(site, description string) head.Head {
	page := PublicPage(site, "/", description)
	page.TitleTemplate = "%s"
	page.Schemas = []head.Schema{
		jsonld.WebSite{Name: "Scritto", URL: site + "/"},
		jsonld.Organization{Name: "Scritto", URL: site + "/", Logo: site + "/icon.png"},
		jsonld.Thing{
			"@type":               "SoftwareApplication",
			"name":                "Scritto",
			"description":         description,
			"url":                 site + "/",
			"image":               site + "/icon.png",
			"downloadUrl":         site + "/download",
			"applicationCategory": "CommunicationApplication",
			"operatingSystem":     "macOS, Linux",
			"offers": map[string]any{
				"@type":         "Offer",
				"price":         "49.00",
				"priceCurrency": "EUR",
				"url":           site + "/pricing",
			},
		},
	}
	return page
}
