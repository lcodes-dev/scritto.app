package computers

import (
	"net/http"

	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/licences"
	"app/models"
)

// Destroy deactivates the licence on one computer, which frees its place for
// another computer.
func Destroy(r *web.Request) *web.Response {
	computer, err := model.Query[models.ActivatedComputer]().With("licence").FromRoute(r, "computer")
	if err != nil {
		return web.Fail(err)
	}
	if computer.Licence.BuyerEmail != models.CurrentUser(r).Email {
		return web.Abort(http.StatusNotFound)
	}
	if err := licences.RemoveComputer(r, computer); err != nil {
		return web.Fail(err)
	}
	return web.Back().With("status", computer.ComputerName+" no longer uses this licence.")
}
