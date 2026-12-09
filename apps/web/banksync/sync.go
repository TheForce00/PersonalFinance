package banksync

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"uuid"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
	"app/plaid"
	"app/services"
)

// HistoricalUpdateComplete is the update status Plaid reports once an item's
// full transaction history has been pulled.
const HistoricalUpdateComplete = "HISTORICAL_UPDATE_COMPLETE"

// maxRestarts is how many times a sync starts its pages over when Plaid's
// data changes while it pages through.
const maxRestarts = 3

// Result is what a sync wrote. UpdateStatus is Plaid's
// transactions_update_status, and Complete reports whether it's
// HISTORICAL_UPDATE_COMPLETE. A skipped sync returns the zero Result.
type Result struct {
	Added, Modified, Removed int
	UpdateStatus             string
	Complete                 bool
}

// SyncItem pulls the item's changes since its cursor from Plaid and applies
// them in one database transaction. It skips (zero Result, nil error) an item
// that isn't active or belongs to the other Plaid environment, and returns
// ErrSyncInProgress while another sync of the item runs.
func SyncItem(ctx context.Context, plaidItemID uuid.UUID) (Result, error) {
	release, err := lockItem(ctx, plaidItemID)
	if err != nil {
		return Result{}, err
	}
	defer release()

	item, err := model.Find[models.PlaidItem](ctx, plaidItemID)
	if err != nil {
		return Result{}, err
	}
	if item.Status != models.ItemActive {
		return Result{}, nil
	}
	if err := CheckEnvironment(ctx, &item); err != nil {
		if _, ok := errors.AsType[*OtherEnvironmentError](err); ok {
			slog.InfoContext(ctx, "skipping the sync of a Plaid item of the other environment", "plaid_item_id", item.ID, "environment", item.Environment)

			return Result{}, nil
		}

		return Result{}, err
	}

	pages, err := fetchPages(ctx, &item)
	if err != nil {
		return Result{}, err
	}

	return apply(ctx, &item, pages)
}

// fetchPages collects every page since the item's cursor. When Plaid's data
// changes mid-way, the pages already read are stale, so it starts over from
// the item's cursor.
func fetchPages(ctx context.Context, item *models.PlaidItem) ([]plaid.SyncPage, error) {
	var start string
	if item.SyncCursor != nil {
		start = *item.SyncCursor
	}

	for restarts := 0; ; restarts++ {
		pages, err := fetchFrom(ctx, item.AccessToken.Value, start)
		if plaid.IsCode(err, "TRANSACTIONS_SYNC_MUTATION_DURING_PAGINATION") && restarts < maxRestarts {
			slog.InfoContext(ctx, "Plaid transactions changed during a sync; starting over", "plaid_item_id", item.ID)

			continue
		}

		return pages, err
	}
}

func fetchFrom(ctx context.Context, accessToken, cursor string) ([]plaid.SyncPage, error) {
	client := services.From(ctx).Plaid

	var pages []plaid.SyncPage
	for {
		page, err := client.SyncTransactions(ctx, accessToken, cursor)
		if err != nil {
			return nil, err
		}
		pages = append(pages, page)
		if !page.HasMore {
			return pages, nil
		}
		cursor = page.NextCursor
	}
}

// RecordError keeps a failed sync's Plaid error on the item, as its error
// code only (never Plaid's message or request details). ITEM_LOGIN_REQUIRED
// also marks the item login_required, so the accounts page asks the user to
// reconnect. Errors that aren't from Plaid leave the item unchanged.
func RecordError(ctx context.Context, plaidItemID uuid.UUID, err error) error {
	plaidErr, ok := errors.AsType[*plaid.Error](err)
	if !ok {
		return nil
	}

	code := plaidErr.Code
	if code == "" {
		code = fmt.Sprintf("HTTP %d", plaidErr.Status)
	}
	values := db.Values{"last_error": code}
	if code == "ITEM_LOGIN_REQUIRED" {
		values["status"] = models.ItemLoginRequired
	}

	_, err = model.Query[models.PlaidItem]().WhereEq("id", plaidItemID).Update(ctx, values)

	return err
}
