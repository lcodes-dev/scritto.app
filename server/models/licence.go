package models

import (
	"fmt"
	"time"
)

type Licence struct {
	ID                 int64               `json:"id"`
	BuyerEmail         string              `json:"buyer_email"`
	CreemLicenceID     string              `json:"creem_licence_id"`
	LicenceKey         string              `json:"licence_key"`
	CreemCheckoutID    string              `json:"creem_checkout_id"`
	CreemCustomerID    string              `json:"creem_customer_id"`
	AmountPaidInCents  int64               `json:"amount_paid_in_cents"`
	Currency           string              `json:"currency"`
	ComputerLimit      *int64              `json:"computer_limit"`
	CreatedAt          time.Time           `json:"created_at"`
	UpdatedAt          time.Time           `json:"updated_at"`
	ActivatedComputers []ActivatedComputer `json:"activated_computers,omitzero" model:"has_many"`
}

// AmountPaid reads like "49 EUR", or "49.50 EUR" when there are cents.
func (licence Licence) AmountPaid() string {
	if licence.AmountPaidInCents%100 == 0 {
		return fmt.Sprintf("%d %s", licence.AmountPaidInCents/100, licence.Currency)
	}
	return fmt.Sprintf("%.2f %s", float64(licence.AmountPaidInCents)/100, licence.Currency)
}

// FreeComputers is how many more computers can use the licence, or -1 when
// there is no limit.
func (licence Licence) FreeComputers() int64 {
	if licence.ComputerLimit == nil {
		return -1
	}
	return max(*licence.ComputerLimit-int64(len(licence.ActivatedComputers)), 0)
}

// Seats has one entry per computer the licence allows, true when in use.
func (licence Licence) Seats() []bool {
	if licence.ComputerLimit == nil {
		return nil
	}
	seats := make([]bool, *licence.ComputerLimit)
	for index := range seats {
		seats[index] = index < len(licence.ActivatedComputers)
	}
	return seats
}

type ActivatedComputer struct {
	ID              int64     `json:"id"`
	LicenceID       int64     `json:"licence_id"`
	CreemInstanceID string    `json:"creem_instance_id"`
	ComputerName    string    `json:"computer_name"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
	Licence         *Licence  `json:"licence,omitzero" model:"belongs_to"`
}
