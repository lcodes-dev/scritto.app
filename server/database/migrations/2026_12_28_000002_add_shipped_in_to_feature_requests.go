package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addShippedInToFeatureRequests(ctx context.Context) error {
	return schema.Alter(ctx, "feature_requests", func(table *schema.Blueprint) {
		table.String("shipped_in").Nullable()
	})
}
