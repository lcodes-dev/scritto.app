package models

import "time"

var FeatureRequestStatuses = []string{"Under review", "Planned", "In progress", "Shipped", "Not planned"}

var FeatureRequestAreas = []string{"Mail", "Tasks", "Notes", "Calendar", "Integrations", "Themes"}

var FeatureRequestAreaIcons = map[string]string{
	"Mail":         "envelope",
	"Tasks":        "check-circle",
	"Notes":        "document-text",
	"Calendar":     "calendar",
	"Integrations": "puzzle-piece",
	"Themes":       "swatch",
}

type FeatureRequest struct {
	ID        int64     `json:"id"`
	UserID    int64     `json:"user_id"`
	Title     string    `json:"title"`
	Details   string    `json:"details"`
	Area      string    `json:"area"`
	Status    string    `json:"status" db:",default"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`

	Votes      []FeatureRequestVote `json:"votes,omitzero" model:"has_many"`
	VotesCount int                  `json:"votes_count" model:"count"`
}

func (request FeatureRequest) StatusClass() string {
	return StatusClassOf(request.Status)
}

// StatusClassOf names the CSS class that colours a status.
func StatusClassOf(status string) string {
	switch status {
	case "Planned":
		return "planned"
	case "In progress":
		return "progress"
	case "Shipped":
		return "good"
	case "Not planned":
		return "no"
	}
	return "review"
}

type FeatureRequestVote struct {
	ID               int64     `json:"id"`
	FeatureRequestID int64     `json:"feature_request_id"`
	UserID           int64     `json:"user_id"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}
