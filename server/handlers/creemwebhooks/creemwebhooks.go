// Package creemwebhooks hears from Creem about payments and refunds. Creem sends an event again until the answer is a
// 2xx, so one that can't be handled yet fails.
package creemwebhooks

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"go.laravel.com/web"

	"app/creem"
	"app/licences"
	"app/services"
)

const maxBodyBytes = 1 << 20

func Store(r *web.Request) *web.Response {
	body, err := io.ReadAll(io.LimitReader(r.Body, maxBodyBytes))
	if err != nil {
		return web.Fail(err)
	}
	if !services.From(r).Creem.IsSignedByCreem(body, r.Header.Get("creem-signature")) {
		return web.Abort(http.StatusUnauthorized)
	}
	var event creem.Event
	if err := json.Unmarshal(body, &event); err != nil {
		return web.Abort(http.StatusBadRequest)
	}
	switch event.Type {
	case creem.CheckoutCompleted:
		err = handle(r, event, func(ctx context.Context, checkout creem.Checkout) error {
			_, err := licences.SavePurchase(ctx, checkout)
			return err
		})
	case creem.RefundCreated:
		err = handle(r, event, licences.RefundPurchase)
	}
	if err != nil {
		return web.Fail(err)
	}
	return web.Text("OK")
}

func handle[T any](ctx context.Context, event creem.Event, do func(ctx context.Context, object T) error) error {
	var object T
	if err := json.Unmarshal(event.Object, &object); err != nil {
		return errors.Join(errors.New("creem sent a "+event.Type+" webhook that can't be read"), err)
	}
	return do(ctx, object)
}
