package banksync

import (
	"context"
	"errors"
	"log/slog"
	"time"
	"uuid"

	"go.laravel.com/cache"
)

// ErrSyncInProgress means another sync of the same item holds its lock. A
// webhook, the schedule and "Sync now" can all start a sync of one item;
// running them one at a time keeps their pages from interleaving and the
// item's cursor from going backwards.
var ErrSyncInProgress = errors.New("banksync: item is already syncing")

// syncLockTTL is longer than the SyncItem job's 5-minute timeout, so the lock
// outlives any sync, while a crashed worker's lock still frees itself.
const syncLockTTL = 10 * time.Minute

// lockItem takes the item's sync lock, returning the function that releases
// it, or ErrSyncInProgress when another sync holds it.
func lockItem(ctx context.Context, itemID uuid.UUID) (release func(), err error) {
	lock := cache.Lock("banksync:item:"+itemID.String(), syncLockTTL)

	acquired, err := lock.Acquire(ctx)
	if err != nil {
		return nil, err
	}
	if !acquired {
		return nil, ErrSyncInProgress
	}

	return func() {
		// A timed-out job's ctx is done; the lock must still be released.
		if _, err := lock.Release(context.WithoutCancel(ctx)); err != nil {
			slog.WarnContext(ctx, "releasing a Plaid item's sync lock failed; it expires on its own", "plaid_item_id", itemID, "error", err)
		}
	}, nil
}
