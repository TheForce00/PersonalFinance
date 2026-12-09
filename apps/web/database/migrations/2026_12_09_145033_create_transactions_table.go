package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createTransactionsTable(ctx context.Context) error {
	return schema.Create(ctx, "transactions", func(table *schema.Blueprint) {
		table.UUID("id").Primary()
		table.ForeignUUID("user_group_id").Index().Constrained().RestrictOnDelete()
		// Indexed by the (account_id, date) index below.
		table.ForeignUUID("account_id").Constrained().RestrictOnDelete()
		table.String("source")
		table.String("plaid_transaction_id").Nullable().Unique()
		table.String("pending_transaction_id").Nullable()
		table.Boolean("pending").Default(false)
		// Plaid's sign: positive is money out.
		table.Decimal("amount", 14, 2)
		table.String("iso_currency_code")
		table.Date("date")
		table.Date("authorized_date").Nullable()
		table.String("name")
		table.String("merchant_name").Nullable()
		table.String("plaid_category_primary")
		table.String("plaid_category_detailed")
		table.String("plaid_category_confidence")
		// NULL until categorized, so a new category never blocks an insert;
		// deleting a category leaves its transactions uncategorized.
		table.ForeignUUID("category_id").Nullable().Index().Constrained().NullOnDelete()
		table.String("category_source").Default("")
		table.Text("notes").Nullable()
		table.JSON("raw").Nullable()
		table.Timestamps()

		table.Index("account_id", "date")
		table.Index("date")
	})
}
