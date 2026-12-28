package models

import (
	"time"

	"go.laravel.com/model"
)

var FeatureRequestStatuses = []string{"Under review", "Planned", "In progress", "Shipped", "Not planned"}

var FeatureRequestAreas = []string{"Mail", "Tasks", "Notes", "Calendar", "Integrations", "Themes"}

type FeatureRequest struct {
	model.Model

	ID        int64     `json:"id"`
	UserID    int64     `json:"user_id"`
	Title     string    `json:"title"`
	Details   string    `json:"details"`
	Area      string    `json:"area"`
	Status    string    `json:"status" db:",default"`
	ShippedIn *string   `json:"shipped_in"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`

	Votes      []FeatureRequestVote `json:"votes,omitzero" model:"has_many"`
	VotesCount int                  `json:"votes_count" model:"count"`
}

// StatusIcon names the icon next to the status, in icons/svg/status.
func (request FeatureRequest) StatusIcon() string {
	switch request.Status {
	case "Planned":
		return "planned"
	case "In progress":
		return "progress"
	case "Shipped":
		return "shipped"
	case "Not planned":
		return "not-planned"
	}
	return "review"
}

type FeatureRequestVote struct {
	model.Model

	ID               int64     `json:"id"`
	FeatureRequestID int64     `json:"feature_request_id"`
	UserID           int64     `json:"user_id"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}
