// Package buying sends people to Creem to pay for a licence, and gives them
// the licence when they come back.
package buying

import (
	"strconv"

	"go.laravel.com/urls"
	"go.laravel.com/web"

	"app/licences"
	"app/models"
	"app/services"
)

func Start(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	returnAddress, err := urls.Route(r, "buy.thank-you")
	if err != nil {
		return web.Fail(err)
	}
	checkout, err := services.From(r).Creem.StartCheckout(r, user.Email, strconv.FormatInt(user.ID, 10), returnAddress)
	if err != nil {
		return web.Fail(err)
	}
	return web.Redirect(checkout.CheckoutURL)
}

// Creem adds checkout_id to the return address. The webhook may not have
// arrived yet, so the checkout is read here too.
func ThankYou(r *web.Request) *web.Response {
	checkoutID := r.URL.Query().Get("checkout_id")
	if checkoutID != "" {
		checkout, err := services.From(r).Creem.FindCheckout(r, checkoutID)
		if err != nil {
			return web.Fail(err)
		}
		if checkout.Metadata["user_id"] == strconv.FormatInt(models.CurrentUser(r).ID, 10) {
			if err := licences.SaveFromPaidCheckout(r, checkout); err != nil {
				return web.Fail(err)
			}
		}
	}
	return web.RedirectRoute("dashboard").With("status", "Thank you for buying Scritto. Your licence key is below.")
}
