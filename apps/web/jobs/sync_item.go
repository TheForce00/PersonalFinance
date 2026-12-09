package jobs

import (
	"context"
	"errors"
	"time"
	"uuid"

	"go.laravel.com/db"
	"go.laravel.com/queue"

	"app/banksync"
	"app/plaid"
)

// SyncItem imports a Plaid item's accounts and transactions. It carries only
// the item's ID, so the access token never sits in the queue.
type SyncItem struct {
	PlaidItemID uuid.UUID
}

func (SyncItem) JobOptions() queue.Options {
	return queue.Options{
		Tries:   3,
		Backoff: []time.Duration{30 * time.Second, 2 * time.Minute},
		Timeout: 5 * time.Minute,
	}
}

// Handle syncs the item. While Plaid is still pulling the item's history,
// it syncs again in 5 minutes.
func (j SyncItem) Handle(ctx context.Context) error {
	result, err := banksync.SyncItem(ctx, j.PlaidItemID)
	switch {
	case errors.Is(err, banksync.ErrSyncInProgress):
		return queue.Release(time.Minute)
	case db.IsNotFound(err):
		return queue.Delete()
	case err != nil:
		if recordErr := banksync.RecordError(ctx, j.PlaidItemID, err); recordErr != nil {
			return errors.Join(err, recordErr)
		}
		// Only the user can fix a login, through Reconnect; retrying can't.
		if plaid.IsCode(err, "ITEM_LOGIN_REQUIRED") {
			return nil
		}

		return err
	}

	// A skipped sync has no update status, and is never repeated.
	if result.UpdateStatus != "" && !result.Complete {
		_, err := queue.Delay(5*time.Minute).Dispatch(ctx, SyncItem{PlaidItemID: j.PlaidItemID})

		return err
	}

	return nil
}
