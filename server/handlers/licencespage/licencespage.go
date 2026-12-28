package licencespage

import (
	"net/http"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/models"
	"app/releases"
	"app/services"
)

type LicencesPage struct {
	Cards []LicenceCard
	// OldRelease is the one to download when no licence includes the newest.
	OldRelease *releases.Release
}

type LicenceCard struct {
	models.Licence
	models.Terms
	// UpdatesAreOver is when the year has ended, and LastRelease then the one it leaves its owner with.
	UpdatesAreOver bool
	LastRelease    releases.Release
	NewestRelease  releases.Release
	// AnotherYearEnds is what buying another year now would give.
	AnotherYearEnds time.Time
}

func Show(r *web.Request) *web.Response {
	licences, err := model.Query[models.Licence]().
		WhereEq("buyer_email", models.CurrentUser(r).Email).
		With("activated_computers", "purchases").
		OrderBy("id").
		Get(r)
	if err != nil {
		return web.Fail(err)
	}
	if len(licences) == 0 {
		return web.View("licences-empty", nil)
	}
	now, repository := date.Now(r), services.From(r).ReleasesRepository
	var page LicencesPage
	includesNewest := false
	for _, licence := range licences {
		card := LicenceCard{Licence: licence, Terms: licence.Terms()}
		if card.CanBeExtended() {
			card.AnotherYearEnds = card.AnotherYearFrom(now)
			if card.UpdatesAreOver = card.UpdatesUntil.Before(now); card.UpdatesAreOver {
				card.LastRelease = releases.LastBefore(r, repository, card.UpdatesUntil)
				card.NewestRelease = releases.Newest(r, repository)
				page.OldRelease = &card.LastRelease
			}
		}
		includesNewest = includesNewest || card.RefundedAt == nil && !card.UpdatesAreOver
		page.Cards = append(page.Cards, card)
	}
	if includesNewest {
		page.OldRelease = nil
	}
	return web.View("licences", page)
}

// Receipt opens Creem's customer page, which has the receipts.
func Receipt(r *web.Request) *web.Response {
	purchase, err := model.Query[models.Purchase]().With("licence").FromRoute(r, "purchase")
	if err != nil {
		return web.Fail(err)
	}
	if purchase.Licence.BuyerEmail != models.CurrentUser(r).Email {
		return web.Abort(http.StatusNotFound)
	}
	portal, err := services.From(r).Creem.CustomerPortalAddress(r, purchase.CreemCustomerID)
	if err != nil {
		return web.Fail(err)
	}
	return web.Redirect(portal)
}
