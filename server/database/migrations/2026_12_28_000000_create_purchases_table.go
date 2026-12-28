package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

// createPurchasesTable gives each payment a row of its own, since a licence can be extended. Licences bought before
// keep theirs: the plan wasn't saved, so what cost at least Lifetime's price counts as Lifetime.
func createPurchasesTable(ctx context.Context) error {
	err := schema.Create(ctx, "purchases", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("licence_id").Constrained().CascadeOnDelete()
		table.String("product")
		table.String("creem_checkout_id")
		table.String("creem_order_id").Index()
		table.String("creem_customer_id")
		table.Integer("amount_paid_in_cents")
		table.String("currency")
		table.Timestamp("bought_at")
		table.Timestamp("refunded_at").Nullable()
		table.Timestamps()
		table.Unique("creem_checkout_id", "licence_id")
	})
	if err != nil {
		return err
	}
	_, err = db.Exec(ctx, `insert into purchases (licence_id, product, creem_checkout_id, creem_order_id, creem_customer_id,
			amount_paid_in_cents, currency, bought_at, created_at, updated_at)
		select id, case when amount_paid_in_cents >= 4900 then 'lifetime' else 'standard' end, creem_checkout_id, '',
			creem_customer_id, amount_paid_in_cents, currency, created_at, created_at, updated_at
		from licences`)
	if err != nil {
		return err
	}
	return schema.Alter(ctx, "licences", func(table *schema.Blueprint) {
		table.DropIndex("licences_creem_checkout_id_index")
		table.DropColumn("creem_checkout_id", "creem_customer_id", "amount_paid_in_cents", "currency")
	})
}
