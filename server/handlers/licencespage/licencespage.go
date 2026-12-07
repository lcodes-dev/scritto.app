package licencespage

import (
	"net/http"

	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/models"
	"app/services"
)

type LicencesPage struct {
	Email    string
	Licences []models.Licence
}

func Show(r *web.Request) *web.Response {
	email := models.CurrentUser(r).Email
	licences, err := model.Query[models.Licence]().
		WhereEq("buyer_email", email).
		With("activated_computers").
		OrderBy("id").
		Get(r)
	if err != nil {
		return web.Fail(err)
	}
	page := LicencesPage{Email: email, Licences: licences}
	if len(licences) == 0 {
		return web.View("licences-empty", page)
	}
	return web.View("licences", page)
}

// Receipt opens Creem's customer page, which has the receipts.
func Receipt(r *web.Request) *web.Response {
	licence, err := model.FromRoute[models.Licence](r, "licence")
	if err != nil {
		return web.Fail(err)
	}
	if licence.BuyerEmail != models.CurrentUser(r).Email {
		return web.Abort(http.StatusNotFound)
	}
	portal, err := services.From(r).Creem.CustomerPortalAddress(r, licence.CreemCustomerID)
	if err != nil {
		return web.Fail(err)
	}
	return web.Redirect(portal)
}
