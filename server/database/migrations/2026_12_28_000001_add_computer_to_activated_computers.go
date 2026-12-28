package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addComputerToActivatedComputers(ctx context.Context) error {
	return schema.Alter(ctx, "activated_computers", func(table *schema.Blueprint) {
		table.String("computer").Nullable()
		table.Unique("licence_id", "computer")
	})
}
