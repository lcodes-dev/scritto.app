// Package trials gives each computer one 7-day trial, as a licence code that
// ends, so the app checks it offline like a bought licence.
package trials

import (
	"net/http"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/licencecodes"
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
	computer := strings.TrimSpace(input.Computer)
	if err != nil || computer == "" || len(computer) > 100 {
		return web.JSON(map[string]string{"message": "Scritto couldn't tell which computer this is."}).WithStatus(http.StatusBadRequest)
	}
	trial, _, err := model.FirstOrCreate[models.Trial](r, db.Values{"computer": computer}, nil)
	if err != nil {
		return web.Fail(err)
	}
	code, err := licencecodes.Make(services.From(r).LicenceSigningKey, licencecodes.Grant{
		For: "trial", Computer: computer, Until: trial.EndsAt().Unix(),
	})
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(map[string]string{"code": code})
}
