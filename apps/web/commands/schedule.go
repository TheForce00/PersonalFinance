package commands

import (
	"context"
	"log/slog"
	"uuid"

	"go.laravel.com/model"
	"go.laravel.com/queue"
	"go.laravel.com/schedule"

	"app/jobs"
	"app/models"
	"app/services"
)

func Schedule(ctx context.Context, s *schedule.Schedule) {
	s.Call("plaid-sync", DispatchPlaidSyncs).Cron("0 */4 * * *").WithoutOverlapping()
}

// DispatchPlaidSyncs queues a SyncItem job for every active item of the
// Plaid environment the app runs against, across all user groups. Items of
// the other environment are never synced: their tokens only work there.
func DispatchPlaidSyncs(ctx context.Context) error {
	env := services.From(ctx).Plaid.Env()
	if env == "" {
		slog.WarnContext(ctx, "skipping the scheduled Plaid sync: PLAID_ENV is not sandbox or production")

		return nil
	}

	itemIDs, err := model.Query[models.PlaidItem]().
		WhereEq("status", models.ItemActive).
		WhereEq("environment", env).
		OrderBy("created_at").
		Pluck[uuid.UUID](ctx, "id")
	if err != nil {
		return err
	}

	for _, id := range itemIDs {
		if _, err := queue.Dispatch(ctx, jobs.SyncItem{PlaidItemID: id}); err != nil {
			return err
		}
	}

	return nil
}
