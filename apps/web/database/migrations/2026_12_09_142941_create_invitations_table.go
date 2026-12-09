package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createInvitationsTable(ctx context.Context) error {
	return schema.Create(ctx, "invitations", func(table *schema.Blueprint) {
		table.UUID("id").Primary()
		table.ForeignUUID("user_group_id").Constrained().CascadeOnDelete()
		table.ForeignUUID("invited_by_id").References("users").CascadeOnDelete()
		table.String("email").Index()
		// SHA-256 of the token, hex-encoded: the token itself is never stored.
		table.String("token_hash").Unique()
		table.Timestamp("expires_at")
		table.Timestamp("accepted_at").Nullable()
		table.Timestamps()
	})
}
