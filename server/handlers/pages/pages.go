package pages

import (
	"net/http"

	"go.laravel.com/head"
	"go.laravel.com/web"

	"app/releases"
	"app/services"
)

type DownloadPage struct {
	Release  releases.Release
	Platform string
	Download releases.Download
}

func Home(r *web.Request) *web.Response {
	return web.View("home", newestRelease(r))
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
