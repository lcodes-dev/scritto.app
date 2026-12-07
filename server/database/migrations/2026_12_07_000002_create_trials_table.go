package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createTrialsTable(ctx context.Context) error {
	return schema.Create(ctx, "trials", func(table *schema.Blueprint) {
		table.ID()
		table.String("computer").Unique()
		table.Timestamps()
	})
}
