package models

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/model"
)

// A licence works on this many computers, unless its key on Creem says otherwise.
const computersPerLicence = 3

type Licence struct {
	model.Model

	ID             int64     `json:"id"`
	BuyerEmail     string    `json:"buyer_email"`
	CreemLicenceID string    `json:"creem_licence_id"`
	LicenceKey     string    `json:"licence_key"`
	ComputerLimit  *int64    `json:"computer_limit"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`

	Purchases          []Purchase          `json:"purchases,omitzero" model:"has_many"`
	ActivatedComputers []ActivatedComputer `json:"activated_computers,omitzero" model:"has_many"`
}

// Terms is what the purchases of a licence add up to.
type Terms struct {
	IsLifetime bool
	// Since is when the licence was bought, or moved to Lifetime.
	Since time.Time
	// UpdatesUntil is zero for Lifetime, which gets every update.
	UpdatesUntil time.Time
	// RefundedAt is set once the licence itself was refunded.
	RefundedAt *time.Time
}

// Terms goes through the purchases from the first to the last, leaving out refunded extras. So a refund puts the licence
// back as if that purchase had never been made, whatever was bought after it. The purchases must be loaded.
func (licence Licence) Terms() Terms {
	purchases := slices.SortedFunc(slices.Values(licence.Purchases), func(a, b Purchase) int {
		return cmp.Or(a.BoughtAt.Compare(b.BoughtAt), cmp.Compare(a.ID, b.ID))
	})
	var terms Terms
	for _, purchase := range purchases {
		if purchase.Product.ExtendsLicence() && purchase.RefundedAt != nil {
			continue
		}
		switch purchase.Product {
		case Standard:
			terms = Terms{Since: purchase.BoughtAt, UpdatesUntil: date.AddYears(purchase.BoughtAt, 1), RefundedAt: purchase.RefundedAt}
		case Lifetime:
			terms = Terms{Since: purchase.BoughtAt, IsLifetime: true, RefundedAt: purchase.RefundedAt}
		case Renewal:
			if !terms.IsLifetime {
				terms.UpdatesUntil = terms.AnotherYearFrom(purchase.BoughtAt)
			}
		case Upgrade:
			if !terms.IsLifetime {
				terms.IsLifetime, terms.Since, terms.UpdatesUntil = true, purchase.BoughtAt, time.Time{}
			}
		}
	}
	return terms
}

// AnotherYearFrom is when updates end if another year is bought on that day: it starts when the current one ends, or on
// the day itself when that has passed.
func (terms Terms) AnotherYearFrom(day time.Time) time.Time {
	if day.Before(terms.UpdatesUntil) {
		day = terms.UpdatesUntil
	}
	return date.AddYears(day, 1)
}

// CanBeExtended says whether another year or the move to Lifetime can be bought.
func (terms Terms) CanBeExtended() bool {
	return !terms.IsLifetime && terms.RefundedAt == nil
}

func (terms Terms) Plan() string {
	if terms.IsLifetime {
		return "Lifetime"
	}
	return "Standard"
}

// Places is how many computers can use the licence.
func (licence Licence) Places() int {
	if licence.ComputerLimit == nil {
		return computersPerLicence
	}
	return int(*licence.ComputerLimit)
}

func (licence Licence) FreePlaces() int {
	return max(licence.Places()-len(licence.ActivatedComputers), 0)
}

// KeyParts are the parts of the key between its dashes.
func (licence Licence) KeyParts() []string {
	return strings.Split(licence.LicenceKey, "-")
}

// An ActivatedComputer takes one place of its licence.
type ActivatedComputer struct {
	model.Model

	ID              int64  `json:"id"`
	LicenceID       int64  `json:"licence_id"`
	CreemInstanceID string `json:"creem_instance_id"`
	// Computer is the hash the app names the computer by. Computers activated before it was kept have none.
	Computer     *string   `json:"computer"`
	ComputerName string    `json:"computer_name"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`

	Licence *Licence `json:"licence,omitzero" model:"belongs_to"`
}

// IsLaptop goes by the computer's name, which is all the site knows about it.
func (computer ActivatedComputer) IsLaptop() bool {
	name := strings.ToLower(computer.ComputerName)
	return strings.Contains(name, "book") || strings.Contains(name, "laptop")
}
