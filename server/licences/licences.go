// Package licences keeps the licences people bought on Creem, and the
// computers each one is activated on.
package licences

import (
	"context"
	"fmt"
	"strconv"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/creem"
	"app/models"
)

// SaveFromPaidCheckout gives the buyer the checkout's licences. Creem's webhook
// and the buyer's return to the site both call it, so it saves each licence once.
func SaveFromPaidCheckout(ctx context.Context, checkout creem.Checkout) error {
	if checkout.Status != "completed" {
		return nil
	}
	buyerUserID, err := strconv.ParseInt(checkout.Metadata["user_id"], 10, 64)
	if err != nil {
		return fmt.Errorf("licences: checkout %s has no buyer user id", checkout.ID)
	}
	for _, licence := range checkout.LicenceKeys {
		_, _, err := model.FirstOrCreate[models.Licence](ctx,
			db.Values{"creem_licence_id": licence.ID},
			db.Values{
				"user_id":           buyerUserID,
				"licence_key":       licence.Key,
				"creem_checkout_id": checkout.ID,
				"computer_limit":    licence.ActivationLimit,
			},
		)
		if err != nil {
			return err
		}
	}
	return nil
}

// RememberActivatedComputer lists the computer under the buyer's licence.
// Keys bought before this site existed have no licence here, and are skipped.
func RememberActivatedComputer(ctx context.Context, creemLicenceID string, instance creem.LicenceInstance) error {
	licence, err := model.Query[models.Licence]().WhereEq("creem_licence_id", creemLicenceID).First(ctx)
	if db.IsNotFound(err) || instance.ID == "" {
		return nil
	}
	if err != nil {
		return err
	}
	return model.Create(ctx, &models.ActivatedComputer{
		LicenceID:       licence.ID,
		CreemInstanceID: instance.ID,
		ComputerName:    instance.Name,
	})
}
