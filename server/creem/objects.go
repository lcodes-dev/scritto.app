package creem

import (
	"bytes"
	"encoding/json"
	"time"
)

type Checkout struct {
	ID          string    `json:"id"`
	Status      string    `json:"status"`
	CheckoutURL string    `json:"checkout_url"`
	Product     Reference `json:"product"`
	Customer    Customer  `json:"customer"`
	Order       Order     `json:"order"`
	LicenceKeys []Licence `json:"license_keys"`
	Metadata    Metadata  `json:"metadata"`
}

func (checkout Checkout) IsPaid() bool { return checkout.Status == "completed" }

// Metadata is what the site adds to a checkout, and Creem sends back with it.
type Metadata struct {
	LicenceID string `json:"licence_id"`
}

type Order struct {
	ID                string `json:"id"`
	AmountPaidInCents int64  `json:"amount_paid"`
	Currency          string `json:"currency"`
	CreatedAt         Moment `json:"created_at"`
}

type Licence struct {
	ID              string    `json:"id"`
	Key             string    `json:"key"`
	Status          string    `json:"status"`
	Activations     int64     `json:"activation"`
	ActivationLimit *int64    `json:"activation_limit"`
	Instances       Instances `json:"instance"`
}

func (licence Licence) isTurnedOff() bool {
	return licence.Status == "disabled" || licence.Status == "expired"
}

// Instance is the licence key on one computer.
type Instance struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Status string `json:"status"`
}

func (instance Instance) isDeactivated() bool { return instance.Status == "deactivated" }

// Instances reads both one instance, as Creem's docs show it, and a list of them, oldest first.
type Instances []Instance

func (instances *Instances) UnmarshalJSON(data []byte) error {
	if !bytes.HasPrefix(data, []byte("{")) {
		return json.Unmarshal(data, (*[]Instance)(instances))
	}
	var instance Instance
	err := json.Unmarshal(data, &instance)
	*instances = Instances{instance}
	return err
}

type Customer struct {
	ID    string `json:"id"`
	Email string `json:"email"`
}

// UnmarshalJSON reads a customer, or only its id: Creem sends either.
func (customer *Customer) UnmarshalJSON(data []byte) error {
	if bytes.HasPrefix(data, []byte(`"`)) {
		return json.Unmarshal(data, &customer.ID)
	}
	type whole Customer
	return json.Unmarshal(data, (*whole)(customer))
}

// Reference is the id of an object, of which Creem sends either the id or the whole.
type Reference string

func (reference *Reference) UnmarshalJSON(data []byte) error {
	if bytes.HasPrefix(data, []byte(`"`)) {
		return json.Unmarshal(data, (*string)(reference))
	}
	var object struct {
		ID string `json:"id"`
	}
	err := json.Unmarshal(data, &object)
	*reference = Reference(object.ID)
	return err
}

// Moment is a time, which Creem sends as text in some objects and as milliseconds in others.
type Moment struct{ time.Time }

func (moment *Moment) UnmarshalJSON(data []byte) error {
	var milliseconds int64
	if json.Unmarshal(data, &milliseconds) == nil {
		if milliseconds > 0 {
			moment.Time = time.UnixMilli(milliseconds).UTC()
		}
		return nil
	}
	return json.Unmarshal(data, &moment.Time)
}
