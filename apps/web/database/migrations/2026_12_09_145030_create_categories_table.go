package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createCategoriesTable(ctx context.Context) error {
	return schema.Create(ctx, "categories", func(table *schema.Blueprint) {
		table.UUID("id").Primary()
		// Indexed by the (user_group_id, plaid_detailed) unique index below.
		table.ForeignUUID("user_group_id").Constrained().RestrictOnDelete()
		// Deleting a category moves its children up first, so a delete that
		// would orphan children is a bug and is refused.
		table.ForeignUUID("parent_id").Nullable().Index().References("categories").RestrictOnDelete()
		table.String("name")
		table.Integer("position").Default(0)
		table.String("plaid_detailed").Nullable()
		table.String("kind")
		table.Timestamps()

		// One category per Plaid category in a group; user-made categories
		// (NULL plaid_detailed) never collide.
		table.Unique("user_group_id", "plaid_detailed")
	})
}
