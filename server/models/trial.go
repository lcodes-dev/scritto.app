package models

import (
	"time"

	"go.laravel.com/model"
)

// A trial is given once per computer, which the app names by a hash of its
// hardware id, so reinstalling Scritto doesn't start a new one.
type Trial struct {
	model.Model

	ID        int64     `json:"id"`
	Computer  string    `json:"computer"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

const TrialLength = 7 * 24 * time.Hour

func (trial Trial) EndsAt() time.Time {
	return trial.CreatedAt.Add(TrialLength)
}
