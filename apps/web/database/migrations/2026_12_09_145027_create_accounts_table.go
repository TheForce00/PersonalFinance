package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createAccountsTable(ctx context.Context) error {
	return schema.Create(ctx, "accounts", func(table *schema.Blueprint) {
		table.UUID("id").Primary()
		table.ForeignUUID("user_group_id").Index().Constrained().RestrictOnDelete()
		table.ForeignUUID("user_id").Index().Constrained().RestrictOnDelete()
		table.String("source")
		// Removing a bank link marks the item removed; it never deletes the
		// item's accounts.
		table.ForeignUUID("plaid_item_id").Nullable().Index().Constrained().RestrictOnDelete()
		// NULL for manual accounts. A unique index allows many NULLs on both
		// SQLite and PostgreSQL.
		table.String("plaid_account_id").Nullable().Unique()
		table.String("name")
		table.String("official_name")
		table.String("mask")
		table.String("type")
		table.String("subtype")
		table.Decimal("current_balance", 14, 2).Nullable()
		table.Decimal("available_balance", 14, 2).Nullable()
		table.Decimal("credit_limit", 14, 2).Nullable()
		table.String("iso_currency_code")
		table.Boolean("hidden").Default(false)
		table.Timestamps()
	})
}
