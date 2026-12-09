package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// addWarningToPlaidItemsTable keeps Plaid's advisory webhooks (such as
// PENDING_EXPIRATION) apart from last_error, which every successful sync
// clears.
func addWarningToPlaidItemsTable(ctx context.Context) error {
	return schema.Alter(ctx, "plaid_items", func(table *schema.Blueprint) {
		table.String("warning").Nullable()
		table.Timestamp("warning_at").Nullable()
	})
}
