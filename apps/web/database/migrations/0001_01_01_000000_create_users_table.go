package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createUsersTable(ctx context.Context) error {
	err := schema.Create(ctx, "users", func(table *schema.Blueprint) {
		table.UUID("id").Primary()
		table.String("name")
		table.String("email").Unique()
		table.Timestamp("email_verified_at").Nullable()
		table.String("password")
		table.RememberToken()
		table.Timestamps()
	})
	if err != nil {
		return err
	}

	return schema.Create(ctx, "sessions", func(table *schema.Blueprint) {
		table.String("id").Primary()
		table.UUID("user_id").Nullable().Index()
		table.String("ip_address").Length(45).Nullable()
		table.Text("user_agent").Nullable()
		table.LongText("payload")
		table.Timestamp("last_activity").Index()
	})
}
