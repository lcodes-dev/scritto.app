// Package trials gives each computer one 7-day trial, as a licence code that
// ends, so the app checks it offline like a bought licence.
package trials

import (
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/licencecodes"
	"app/licences"
	"app/models"
	"app/services"
)

type TrialRequest struct {
	Computer string `json:"computer"`
}

// Store answers a computer that asks again with its first trial's code, so
// the seven days count from the first start.
func Store(r *web.Request) *web.Response {
	input, err := r.Bind[TrialRequest]()
	if err != nil || !licences.IsComputer(input.Computer) {
		return web.Fail(licences.NoComputer)
	}
	trial, _, err := model.FirstOrCreate[models.Trial](r, db.Values{"computer": input.Computer}, nil)
	if err != nil {
		return web.Fail(err)
	}
	code, err := services.From(r).LicenceSigningKey.Sign(licencecodes.Grant{
		For: "trial", Computer: input.Computer, Until: trial.EndsAt().Unix(),
	})
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(map[string]string{"code": code})
}
