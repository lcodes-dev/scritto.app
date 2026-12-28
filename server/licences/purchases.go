// Package licences turns payments on Creem into licences, and licences into codes for the computers that use them.
package licences

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/cache"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/creem"
	"app/models"
	"app/services"
)

// ErrNotFinished means that Creem hasn't confirmed the payment, or hasn't made the licence key yet.
var ErrNotFinished = errors.New("licences: Creem hasn't finished this checkout yet")

// SavePurchase keeps what was paid for in the checkout, and returns it with its licence. Creem's webhook and the buyer's
// return to the site both call it, in any order and more than once, so it saves each payment once.
func SavePurchase(ctx context.Context, checkout creem.Checkout) (models.Purchase, error) {
	product, known := services.From(ctx).ProductOf(string(checkout.Product))
	if !known {
		return models.Purchase{}, fmt.Errorf("licences: checkout %s is for product %q, which isn't in the settings", checkout.ID, checkout.Product)
	}
	if !checkout.IsPaid() {
		return models.Purchase{}, ErrNotFinished
	}
	return db.TransactionValueWithAttempts(ctx, 3, func(ctx context.Context) (models.Purchase, error) {
		licence, err := licenceFor(ctx, product, checkout)
		if err != nil {
			return models.Purchase{}, err
		}
		boughtAt := checkout.Order.CreatedAt.Time
		if boughtAt.IsZero() {
			boughtAt = date.Now(ctx)
		}
		purchase, _, err := model.FirstOrCreate[models.Purchase](ctx,
			db.Values{"creem_checkout_id": checkout.ID, "licence_id": licence.ID},
			db.Values{
				"product":              product,
				"creem_order_id":       checkout.Order.ID,
				"creem_customer_id":    checkout.Customer.ID,
				"amount_paid_in_cents": checkout.Order.AmountPaidInCents,
				"currency":             checkout.Order.Currency,
				"bought_at":            boughtAt,
			})
		if err != nil {
			return purchase, err
		}
		return purchase, model.Load(ctx, &purchase, "licence.purchases")
	})
}

// licenceFor finds the licence that is extended, which the site named when it started the checkout, or makes the new one.
func licenceFor(ctx context.Context, product models.Product, checkout creem.Checkout) (models.Licence, error) {
	if product.ExtendsLicence() {
		licence, err := model.Find[models.Licence](ctx, checkout.Metadata.LicenceID)
		if db.IsNotFound(err) {
			return licence, fmt.Errorf("licences: checkout %s extends licence %q, which doesn't exist", checkout.ID, checkout.Metadata.LicenceID)
		}
		return licence, err
	}
	if len(checkout.LicenceKeys) == 0 || checkout.Customer.Email == "" {
		return models.Licence{}, ErrNotFinished
	}
	key := checkout.LicenceKeys[0]
	licence, _, err := model.FirstOrCreate[models.Licence](ctx,
		db.Values{"creem_licence_id": key.ID},
		db.Values{
			"buyer_email":    strings.ToLower(checkout.Customer.Email),
			"licence_key":    key.Key,
			"computer_limit": key.ActivationLimit,
		})
	return licence, err
}

// PurchaseNotFoundError is a refund of a purchase the site hasn't seen yet. Its status makes Creem send the webhook again.
type PurchaseNotFoundError struct{ CheckoutID string }

func (err PurchaseNotFoundError) Error() string {
	return fmt.Sprintf("licences: no purchase to refund for checkout %q", err.CheckoutID)
}

func (PurchaseNotFoundError) StatusCode() int { return http.StatusConflict }

// RefundPurchase marks the purchase as refunded. For another year or the move to Lifetime, that puts the licence back;
// for the licence itself it frees its computers too. A partial refund changes nothing. If Creem can't be reached halfway,
// doing it again finishes it.
func RefundPurchase(ctx context.Context, refund creem.Refund) error {
	if !refund.IsFull() {
		return nil
	}
	column, id := "creem_checkout_id", refund.Checkout
	if id == "" {
		column, id = "creem_order_id", refund.Order
	}
	purchase, err := model.Query[models.Purchase]().WhereEq(column, string(id)).First(ctx)
	if id == "" || db.IsNotFound(err) {
		return PurchaseNotFoundError{string(id)}
	}
	if err != nil {
		return err
	}
	return whileLocked(ctx, purchase.LicenceID, func(ctx context.Context) error {
		if purchase.RefundedAt == nil {
			if err := model.Update(ctx, &purchase, db.Values{"refunded_at": date.Now(ctx)}); err != nil {
				return err
			}
		}
		if purchase.Product.ExtendsLicence() {
			return nil
		}
		licence, err := model.Query[models.Licence]().With("activated_computers").Find(ctx, purchase.LicenceID)
		if err != nil {
			return err
		}
		for _, computer := range licence.ActivatedComputers {
			if err := deactivate(ctx, licence, computer); err != nil {
				return err
			}
		}
		return nil
	})
}

// whileLocked runs what changes a licence's computers one at a time, because it asks Creem in between.
func whileLocked(ctx context.Context, licenceID int64, change func(ctx context.Context) error) error {
	return cache.Lock(fmt.Sprintf("licence:%d", licenceID), time.Minute).BlockRun(ctx, 10*time.Second, change)
}

// FromCheckout asks Creem about the checkout somebody came back from, and saves what they paid for. Trouble on Creem's
// side counts as not finished, since its webhook will tell the site as well.
func FromCheckout(ctx context.Context, checkoutID string) (models.Purchase, error) {
	if checkoutID == "" {
		return models.Purchase{}, creem.ErrCheckoutNotFound
	}
	checkout, err := services.From(ctx).Creem.FindCheckout(ctx, checkoutID)
	if errors.Is(err, creem.ErrCheckoutNotFound) {
		return models.Purchase{}, err
	}
	if err != nil {
		laravel.Report(ctx, err)
		return models.Purchase{}, ErrNotFinished
	}
	return SavePurchase(ctx, checkout)
}
