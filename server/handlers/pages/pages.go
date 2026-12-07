package pages

import (
	"go.laravel.com/web"

	"app/services"
)

type DownloadAddresses struct {
	Mac   string
	Linux string
}

func Home(r *web.Request) *web.Response {
	return web.View("home", downloadAddresses(r))
}

func Download(r *web.Request) *web.Response {
	return web.View("download", downloadAddresses(r))
}

func downloadAddresses(r *web.Request) DownloadAddresses {
	site := services.From(r)
	return DownloadAddresses{Mac: site.MacDownloadAddress, Linux: site.LinuxDownloadAddress}
}
