package themechoices

import (
	"net/http"

	"go.laravel.com/cookie"
	"go.laravel.com/web"

	"app/themes"
)

func Store(r *web.Request) *web.Response {
	theme, found := themes.Find(r.FormValue("theme"))
	if !found {
		return web.Abort(http.StatusUnprocessableEntity)
	}
	return web.Back().WithCookie(cookie.Forever(themes.CookieName, theme.Slug))
}
