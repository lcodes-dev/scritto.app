// Package licencerefreshes is what the Scritto app calls before it looks for an update, to learn of another year or the
// move to Lifetime. Computers without a place on the licence get none here.
package licencerefreshes

import (
	"go.laravel.com/web"

	"app/licences"
)

type RefreshRequest struct {
	Key      string `json:"key"`
	Computer string `json:"computer"`
}

func Store(r *web.Request) *web.Response {
	input, err := r.Bind[RefreshRequest]()
	if err != nil || !licences.IsComputer(input.Computer) {
		return web.Fail(licences.NoComputer)
	}
	code, err := licences.Refresh(r, input.Key, input.Computer)
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(map[string]string{"code": code})
}
