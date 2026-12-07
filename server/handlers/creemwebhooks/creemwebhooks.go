package creemwebhooks

import (
	"encoding/json"
	"io"
	"net/http"

	"go.laravel.com/web"

	"app/creem"
	"app/licences"
	"app/services"
)

func Store(r *web.Request) *web.Response {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return web.Fail(err)
	}
	if !services.From(r).Creem.IsSignedByCreem(body, r.Header.Get("creem-signature")) {
		return web.Abort(http.StatusUnauthorized)
	}
	var event creem.CheckoutEvent
	if err := json.Unmarshal(body, &event); err != nil {
		return web.Abort(http.StatusBadRequest)
	}
	if event.EventType == "checkout.completed" {
		if _, err := licences.SaveFromPaidCheckout(r, event.Checkout); err != nil {
			return web.Fail(err)
		}
	}
	return web.Text("OK")
}
