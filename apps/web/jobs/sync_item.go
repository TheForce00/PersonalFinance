package jobs

import (
	"context"
	"uuid"
)

// SyncItem imports a Plaid item's accounts and transactions. It carries only
// the item's ID, so the access token never sits in the queue.
type SyncItem struct {
	PlaidItemID uuid.UUID
}

// Handle does nothing yet: the sync engine is implemented in Task 7.
func (j SyncItem) Handle(ctx context.Context) error {
	return nil
}
