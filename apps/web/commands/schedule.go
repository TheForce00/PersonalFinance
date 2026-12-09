package commands

import (
	"context"
	"errors"
	"log/slog"

	"go.laravel.com/queue"
	"go.laravel.com/schedule"

	"app/banksync"
	"app/jobs"
	"app/plaid"
)

func Schedule(ctx context.Context, s *schedule.Schedule) {
	s.Call("plaid-sync", DispatchPlaidSyncs).Cron("0 */4 * * *").WithoutOverlapping()
}

// DispatchPlaidSyncs queues a SyncItem job for every item that can sync,
// across all user groups. Items of the other Plaid environment are never
// synced: their tokens only work there.
func DispatchPlaidSyncs(ctx context.Context) error {
	itemIDs, err := banksync.SyncableItemIDs(ctx)
	if errors.Is(err, plaid.ErrNotConfigured) {
		slog.WarnContext(ctx, "skipping the scheduled Plaid sync: PLAID_ENV is not sandbox or production")

		return nil
	}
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
