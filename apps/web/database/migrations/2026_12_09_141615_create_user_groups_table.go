package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createUserGroupsTable(ctx context.Context) error {
	return schema.Create(ctx, "user_groups", func(table *schema.Blueprint) {
		table.UUID("id").Primary()
		table.String("name")
		table.Timestamps()
	})
}
