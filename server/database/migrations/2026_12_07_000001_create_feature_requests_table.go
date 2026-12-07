package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createFeatureRequestsTable(ctx context.Context) error {
	err := schema.Create(ctx, "feature_requests", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.String("title")
		table.Text("details")
		table.String("area")
		table.String("status").Default("Under review")
		table.Timestamps()
	})
	if err != nil {
		return err
	}

	return schema.Create(ctx, "feature_request_votes", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("feature_request_id").Constrained().CascadeOnDelete()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.Timestamps()
		table.Unique("feature_request_id", "user_id")
	})
}
