// Package extending sells another year of updates and the move to Lifetime, for a licence somebody already has.
package extending

import (
	"errors"
	"net/http"
	"strconv"

	"go.laravel.com/model"
	"go.laravel.com/urls"
	"go.laravel.com/web"

	"app/creem"
	"app/licences"
	"app/models"
	"app/services"
)

func StartRenewal(r *web.Request) *web.Response { return start(r, models.Renewal) }

func StartUpgrade(r *web.Request) *web.Response { return start(r, models.Upgrade) }

func start(r *web.Request, product models.Product) *web.Response {
	licence, err := model.Query[models.Licence]().
		WhereEq("buyer_email", models.CurrentUser(r).Email).
		With("purchases").
		FromRoute(r, "licence")
	if err != nil {
		return web.Fail(err)
	}
	if !licence.Terms().CanBeExtended() {
		return web.Abort(http.StatusForbidden)
	}
	returnAddress, err := urls.Route(r, "licences.extended")
	if err != nil {
		return web.Fail(err)
	}
	checkout, err := services.From(r).Creem.StartCheckout(r, creem.CheckoutRequest{
		ProductID:     services.From(r).ProductIDs[product],
		ReturnAddress: returnAddress,
		BuyerEmail:    licence.BuyerEmail,
		LicenceID:     strconv.FormatInt(licence.ID, 10),
	})
	if err != nil {
		return web.Fail(err)
	}
	return web.Redirect(checkout.CheckoutURL)
}

// Finish is where Creem sends people after they paid.
func Finish(r *web.Request) *web.Response {
	back := web.RedirectRoute("licences")
	purchase, err := licences.FromCheckout(r, r.URL.Query().Get("checkout_id"))
	switch {
	case errors.Is(err, licences.ErrNotFinished):
		return back.With("status", "Creem is still confirming your payment.").
			With("detail", "Your licence changes by itself as soon as it has. Refresh this page in a minute.")
	case err != nil:
		return web.Fail(err)
	case purchase.Licence.BuyerEmail != models.CurrentUser(r).Email:
		return web.Abort(http.StatusNotFound)
	}
	const same = " The key and your computers are the same as before, and Scritto shows "
	if terms := purchase.Licence.Terms(); terms.IsLifetime {
		back.With("status", "Your licence is now Lifetime").
			With("detail", "Your "+purchase.AmountPaid()+" payment went through."+same+"Lifetime the next time it checks for updates.")
	} else {
		back.With("status", "You have updates until "+terms.UpdatesUntil.Format("2 January 2006")).
			With("detail", "Your "+purchase.AmountPaid()+" payment went through."+same+"the new date the next time it checks for updates.")
	}
	return back
}
