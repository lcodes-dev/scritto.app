package account

import (
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/models"
)

type AccountPage struct {
	Email    string
	Licences []models.Licence
}

func Show(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	licences, err := model.Query[models.Licence]().
		WhereEq("user_id", user.ID).
		With("activated_computers").
		OrderBy("id").
		Get(r)
	if err != nil {
		return web.Fail(err)
	}
	return web.View("account", AccountPage{Email: user.Email, Licences: licences})
}
