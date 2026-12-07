package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createLicencesTable(ctx context.Context) error {
	err := schema.Create(ctx, "licences", func(table *schema.Blueprint) {
		table.ID()
		table.String("buyer_email").Index()
		table.String("creem_licence_id").Unique()
		table.String("licence_key").Unique()
		table.String("creem_checkout_id").Index()
		table.String("creem_customer_id")
		table.Integer("amount_paid_in_cents")
		table.String("currency")
		table.Integer("computer_limit").Nullable()
		table.Timestamps()
	})
	if err != nil {
		return err
	}

	return schema.Create(ctx, "activated_computers", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("licence_id").Constrained().CascadeOnDelete()
		table.String("creem_instance_id").Unique()
		table.String("computer_name")
		table.Timestamps()
	})
}
