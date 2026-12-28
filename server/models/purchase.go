package models

import (
	"fmt"
	"time"

	"go.laravel.com/model"
)

// Product is one of the four things Creem sells for the site.
type Product string

const (
	Standard Product = "standard"
	Lifetime Product = "lifetime"
	Renewal  Product = "renewal"
	Upgrade  Product = "upgrade"
)

// ExtendsLicence tells another year and the move to Lifetime from the products that come with a new key.
func (product Product) ExtendsLicence() bool {
	return product == Renewal || product == Upgrade
}

// Name is how the Licences page lists the product.
func (product Product) Name() string {
	switch product {
	case Standard:
		return "Standard"
	case Renewal:
		return "Another year"
	}
	return "Lifetime"
}

// A Purchase is one payment for a licence: the licence itself, another year of updates or the move to Lifetime.
type Purchase struct {
	model.Model

	ID                int64      `json:"id"`
	LicenceID         int64      `json:"licence_id"`
	Product           Product    `json:"product"`
	CreemCheckoutID   string     `json:"creem_checkout_id"`
	CreemOrderID      string     `json:"creem_order_id"`
	CreemCustomerID   string     `json:"creem_customer_id"`
	AmountPaidInCents int64      `json:"amount_paid_in_cents"`
	Currency          string     `json:"currency"`
	BoughtAt          time.Time  `json:"bought_at"`
	RefundedAt        *time.Time `json:"refunded_at"`
	CreatedAt         time.Time  `json:"created_at"`
	UpdatedAt         time.Time  `json:"updated_at"`

	Licence *Licence `json:"licence,omitzero" model:"belongs_to"`
}

// AmountPaid reads like "$24", or "24.50 EUR" in another currency.
func (purchase Purchase) AmountPaid() string {
	amount := fmt.Sprintf("%d", purchase.AmountPaidInCents/100)
	if purchase.AmountPaidInCents%100 != 0 {
		amount = fmt.Sprintf("%.2f", float64(purchase.AmountPaidInCents)/100)
	}
	if purchase.Currency == "USD" {
		return "$" + amount
	}
	return amount + " " + purchase.Currency
}
