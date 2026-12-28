package pages

import (
	"net/http"

	"go.laravel.com/config"
	"go.laravel.com/head"
	"go.laravel.com/web"

	"app/handlers/searchengines"
	"app/releases"
	"app/services"
)

type DownloadPage struct {
	Release  releases.Release
	Platform string
	Download releases.Download
}

// Home shows a page about the open source app until COMING_SOON is turned off.
func Home(r *web.Request) *web.Response {
	site := config.From(r).App.URL
	if services.From(r).ComingSoon {
		head.Merge(r, searchengines.HomePageBeforeLaunch(site))
		return web.View("home-before-launch", nil)
	}
	head.Merge(r, searchengines.HomePage(site))
	return web.View("home", nil)
}

// HomeUntilLaunch sends visitors home from the pages that need payments, a
// download or an account, while COMING_SOON is on.
func HomeUntilLaunch(r *web.Request, next web.Next) *web.Response {
	if services.From(r).ComingSoon {
		return web.RedirectRoute("home")
	}
	return next(r)
}

func Download(r *web.Request) *web.Response {
	return web.View("download", newestRelease(r))
}

// DownloadStarted thanks the visitor while the browser downloads the file.
func DownloadStarted(r *web.Request) *web.Response {
	release := newestRelease(r)
	page := DownloadPage{Release: release, Platform: r.PathValue("platform")}
	switch page.Platform {
	case "mac":
		page.Download = release.MacDownload
	case "linux":
		page.Download = release.LinuxAppImage
	default:
		return NotFound(r)
	}
	return web.View("download-started", page)
}

func NotFound(r *web.Request) *web.Response {
	head.Merge(r, head.Head{Robots: "noindex"})
	return web.View("not-found", r.URL.Path).WithStatus(http.StatusNotFound)
}

func newestRelease(r *web.Request) releases.Release {
	return releases.Newest(r, services.From(r).ReleasesRepository)
}
