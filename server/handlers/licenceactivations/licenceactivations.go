// Package licenceactivations is what the Scritto app calls once with the licence key from the buyer's email. It answers
// with a licence code for that computer only, which the app then checks offline.
package licenceactivations

import (
	"cmp"
	"net/http"

	"go.laravel.com/web"

	"app/licences"
)

type ActivationRequest struct {
	Key          string `json:"key"`
	Computer     string `json:"computer"`
	ComputerName string `json:"instance_name"`
}

func Store(r *web.Request) *web.Response {
	input, err := r.Bind[ActivationRequest]()
	if err != nil || input.Key == "" {
		return web.Fail(licences.Refusal{Status: http.StatusBadRequest, Reason: "invalid_request", Message: "Type the licence key from your email."})
	}
	if !licences.IsComputer(input.Computer) {
		return web.Fail(licences.NoComputer)
	}
	code, err := licences.Activate(r, input.Key, input.Computer, cmp.Or(input.ComputerName, "A computer"))
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(map[string]string{"code": code})
}
