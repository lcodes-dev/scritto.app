package models

import "time"

type FeatureRequest struct {
	ID        int64     `json:"id"`
	UserID    int64     `json:"user_id"`
	Title     string    `json:"title"`
	Details   string    `json:"details"`
	Status    string    `json:"status" db:",default"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`

	Votes      []FeatureRequestVote `json:"votes,omitzero" model:"has_many"`
	VotesCount int                  `json:"votes_count" model:"count"`
}

type FeatureRequestVote struct {
	ID               int64     `json:"id"`
	FeatureRequestID int64     `json:"feature_request_id"`
	UserID           int64     `json:"user_id"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}
