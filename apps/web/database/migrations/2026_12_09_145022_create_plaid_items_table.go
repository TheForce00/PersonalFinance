package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createPlaidItemsTable(ctx context.Context) error {
	return schema.Create(ctx, "plaid_items", func(table *schema.Blueprint) {
		table.UUID("id").Primary()
		// Finance rows block deleting their group or user, so they are never
		// lost as a side effect.
		table.ForeignUUID("user_group_id").Index().Constrained().RestrictOnDelete()
		table.ForeignUUID("user_id").Index().Constrained().RestrictOnDelete()
		table.String("environment")
		table.String("item_id").Unique()
		// Encrypted with APP_KEY; ciphertext is longer than a string column.
		table.Text("access_token")
		table.String("institution_id")
		table.String("institution_name")
		table.Text("sync_cursor").Nullable()
		table.String("update_status").Default("")
		table.String("status").Default("active")
		table.Text("last_error").Nullable()
		table.Timestamp("last_synced_at").Nullable()
		table.Timestamps()
	})
}
