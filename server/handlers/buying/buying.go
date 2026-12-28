// Package buying sends people to Creem to pay for a licence, and shows them
// the licence key when they come back.
package buying

import (
	"go.laravel.com/urls"
	"go.laravel.com/web"

	"app/creem"
	"app/licences"
	"app/models"
	"app/services"
)

func StartStandard(r *web.Request) *web.Response { return start(r, creem.Standard) }

func StartLifetime(r *web.Request) *web.Response { return start(r, creem.Lifetime) }

func start(r *web.Request, plan creem.Plan) *web.Response {
	returnAddress, err := urls.Route(r, "buy.thank-you")
	if err != nil {
		return web.Fail(err)
	}
	checkout, err := services.From(r).Creem.StartCheckout(r, plan, returnAddress)
	if err != nil {
		return web.Fail(err)
	}
	return web.Redirect(checkout.CheckoutURL)
}

type ThankYouPage struct {
	BuyerEmail string
	Licences   []models.Licence
}

// Creem adds checkout_id to the return address. The webhook may not have
// arrived yet, so the checkout is read here too.
func ThankYou(r *web.Request) *web.Response {
	checkout, err := services.From(r).Creem.FindCheckout(r, r.URL.Query().Get("checkout_id"))
	if err != nil {
		return web.Fail(err)
	}
	saved, err := licences.SaveFromPaidCheckout(r, checkout)
	if err != nil {
		return web.Fail(err)
	}
	return web.View("thank-you", ThankYouPage{BuyerEmail: checkout.Customer.Email, Licences: saved})
}
