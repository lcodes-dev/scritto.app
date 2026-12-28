// Package buying sends people to Creem to pay for a licence, and shows them
// the licence key when they come back.
package buying

import (
	"errors"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/urls"
	"go.laravel.com/web"

	"app/creem"
	"app/licences"
	"app/models"
	"app/services"
)

// The page is for people who just paid. An older address of it, from a browser's history, asks to sign in for the key.
const keyShownFor = 24 * time.Hour

func StartStandard(r *web.Request) *web.Response { return start(r, models.Standard) }

func StartLifetime(r *web.Request) *web.Response { return start(r, models.Lifetime) }

func start(r *web.Request, product models.Product) *web.Response {
	returnAddress, err := urls.Route(r, "buy.thank-you")
	if err != nil {
		return web.Fail(err)
	}
	request := creem.CheckoutRequest{ProductID: services.From(r).ProductIDs[product], ReturnAddress: returnAddress}
	if user := models.CurrentUser(r); user != nil {
		request.BuyerEmail = user.Email
	}
	checkout, err := services.From(r).Creem.StartCheckout(r, request)
	if err != nil {
		return web.Fail(err)
	}
	return web.Redirect(checkout.CheckoutURL)
}

type ThankYouPage struct {
	// Purchase is nil until Creem has confirmed the payment.
	Purchase *models.Purchase
	Terms    models.Terms
	ShowsKey bool
}

// ThankYou reads the checkout that Creem adds to the return address, since the webhook may not have arrived yet.
func ThankYou(r *web.Request) *web.Response {
	purchase, err := licences.FromCheckout(r, r.URL.Query().Get("checkout_id"))
	var page ThankYouPage
	switch {
	case errors.Is(err, licences.ErrNotFinished):
	case err != nil:
		return web.Fail(err)
	case purchase.Product.ExtendsLicence():
		return web.RedirectRoute("licences")
	default:
		page = ThankYouPage{
			Purchase: &purchase,
			Terms:    purchase.Licence.Terms(),
			ShowsKey: purchase.RefundedAt == nil && date.Now(r).Sub(purchase.BoughtAt) < keyShownFor,
		}
	}
	return web.View("thank-you", page).
		WithHeader("Cache-Control", "no-store").
		WithHeader("Referrer-Policy", "no-referrer")
}
