// Package licenceactivations is what the Scritto app calls once with the
// licence key from the buyer's email. It activates the key on Creem for that
// computer and answers with a licence code for that computer only, which the
// app then checks offline.
package licenceactivations

import (
	"errors"
	"net/http"
	"strings"

	"go.laravel.com/web"

	"app/creem"
	"app/licencecodes"
	"app/licences"
	"app/services"
)

type ActivationRequest struct {
	Key          string `json:"key"`
	ComputerName string `json:"instance_name"`
	Computer     string `json:"computer"`
}

func Store(r *web.Request) *web.Response {
	input, err := r.Bind[ActivationRequest]()
	licenceKey := strings.TrimSpace(input.Key)
	if err != nil || licenceKey == "" {
		return message(http.StatusBadRequest, "Type the licence key from your email.")
	}
	computerName := strings.TrimSpace(input.ComputerName)
	if computerName == "" {
		computerName = "A computer"
	}

	site := services.From(r)
	licence, instance, err := site.Creem.ActivateLicenceKey(r, licenceKey, computerName)
	switch {
	case errors.Is(err, creem.ErrLicenceKeyNotFound):
		return message(http.StatusNotFound, "This licence key isn't right. Please copy it again from your email.")
	case errors.Is(err, creem.ErrComputerLimitReached):
		return message(http.StatusForbidden, "This licence key is already used on as many computers as it allows. You can free one on scritto.app/licences.")
	case err != nil:
		return message(http.StatusBadGateway, "The licence couldn't be checked just now. Please try again later.")
	case licence.Status != "active":
		return message(http.StatusForbidden, "This licence key is no longer active.")
	}

	if err := licences.RememberActivatedComputer(r, licence.ID, instance); err != nil {
		return web.Fail(err)
	}
	code, err := licencecodes.Make(site.LicenceSigningKey, licencecodes.Grant{For: licenceKey, Computer: strings.TrimSpace(input.Computer)})
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(map[string]string{"code": code})
}

func message(status int, text string) *web.Response {
	return web.JSON(map[string]string{"message": text}).WithStatus(status)
}
