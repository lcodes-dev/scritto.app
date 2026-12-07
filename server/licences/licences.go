// Package licences keeps the licences people bought on Creem, and the
// computers each one is activated on.
package licences

import (
	"context"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/creem"
	"app/models"
)

// SaveFromPaidCheckout keeps the checkout's licences under the buyer's email.
// Creem's webhook and the buyer's return to the site both call it, so it saves
// each licence once.
func SaveFromPaidCheckout(ctx context.Context, checkout creem.Checkout) ([]models.Licence, error) {
	if checkout.Status != "completed" {
		return nil, nil
	}
	var saved []models.Licence
	for _, licence := range checkout.LicenceKeys {
		licence, _, err := model.FirstOrCreate[models.Licence](ctx,
			db.Values{"creem_licence_id": licence.ID},
			db.Values{
				"buyer_email":          strings.ToLower(checkout.Customer.Email),
				"licence_key":          licence.Key,
				"creem_checkout_id":    checkout.ID,
				"creem_customer_id":    checkout.Customer.ID,
				"amount_paid_in_cents": checkout.Order.AmountPaidInCents / int64(len(checkout.LicenceKeys)),
				"currency":             checkout.Order.Currency,
				"computer_limit":       licence.ActivationLimit,
			},
		)
		if err != nil {
			return nil, err
		}
		saved = append(saved, licence)
	}
	return saved, nil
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
