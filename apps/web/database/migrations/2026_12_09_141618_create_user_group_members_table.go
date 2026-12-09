package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createUserGroupMembersTable(ctx context.Context) error {
	return schema.Create(ctx, "user_group_members", func(table *schema.Blueprint) {
		table.UUID("id").Primary()
		table.ForeignUUID("user_group_id").Constrained().CascadeOnDelete()
		// One group per user in v1; dropping this unique index later allows
		// multi-group membership with a group switcher.
		table.ForeignUUID("user_id").Unique().Constrained().CascadeOnDelete()
		table.String("role")
		table.Timestamps()
	})
}
