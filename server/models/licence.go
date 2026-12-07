package models

import "time"

type Licence struct {
	ID                 int64               `json:"id"`
	UserID             int64               `json:"user_id"`
	CreemLicenceID     string              `json:"creem_licence_id"`
	LicenceKey         string              `json:"licence_key"`
	CreemCheckoutID    string              `json:"creem_checkout_id"`
	ComputerLimit      *int64              `json:"computer_limit"`
	CreatedAt          time.Time           `json:"created_at"`
	UpdatedAt          time.Time           `json:"updated_at"`
	ActivatedComputers []ActivatedComputer `json:"activated_computers,omitzero" model:"has_many"`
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
