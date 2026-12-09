package banksync

import (
	"context"
	"errors"
	"fmt"
	"uuid"

	"go.laravel.com/model"

	"app/models"
	"app/plaid"
	"app/services"
)

// What the app may do with an item depends on its status and its Plaid
// environment. These checks are the one place that rule lives; handlers,
// jobs, commands and webhooks ask them instead of comparing statuses.

// ErrItemRemoved means the item was removed at Plaid. Its access token no
// longer works, so the bank has to be linked again.
var ErrItemRemoved = errors.New("banksync: the Plaid item was removed")

// NeedsReconnectError means an item stopped syncing (status login_required
// or error) until the user goes through Reconnect, Plaid Link's update mode.
type NeedsReconnectError struct {
	Institution string
	Status      string
}

func (e *NeedsReconnectError) Error() string {
	return fmt.Sprintf("banksync: the Plaid item is %s and needs Reconnect", e.Status)
}

// OtherEnvironmentError means an item was linked in another Plaid
// environment than PLAID_ENV. Its access token only works on that
// environment's host, so the app leaves the item alone: Plaid answers a
// token from the wrong environment with INVALID_ACCESS_TOKEN, which Remove
// would otherwise take for "already removed".
type OtherEnvironmentError struct {
	Environment string
}

func (e *OtherEnvironmentError) Error() string {
	return fmt.Sprintf("banksync: the Plaid item belongs to the %s environment", e.Environment)
}

// CanManage reports whether the app may act on item at Plaid: Reconnect,
// Remove and webhooks. It returns ErrItemRemoved for a removed item,
// plaid.ErrNotConfigured when PLAID_ENV is invalid, and an
// *OtherEnvironmentError for an item of the other Plaid environment.
func CanManage(ctx context.Context, item *models.PlaidItem) error {
	if item.Status == models.ItemRemoved {
		return ErrItemRemoved
	}
	env := services.From(ctx).Plaid.Env()
	if env == "" {
		return plaid.ErrNotConfigured
	}
	if item.Environment != env {
		return &OtherEnvironmentError{Environment: item.Environment}
	}

	return nil
}

// CanSync reports whether item may sync: CanManage's errors, or a
// *NeedsReconnectError while the item isn't active.
func CanSync(ctx context.Context, item *models.PlaidItem) error {
	if err := CanManage(ctx, item); err != nil {
		return err
	}
	if item.Status != models.ItemActive {
		return &NeedsReconnectError{Institution: item.InstitutionName, Status: item.Status}
	}

	return nil
}

// SyncableItemIDs lists the items CanSync allows, in every user group,
// oldest first. It returns plaid.ErrNotConfigured when PLAID_ENV is invalid.
func SyncableItemIDs(ctx context.Context) ([]uuid.UUID, error) {
	env := services.From(ctx).Plaid.Env()
	if env == "" {
		return nil, plaid.ErrNotConfigured
	}

	return model.Query[models.PlaidItem]().
		WhereEq("status", models.ItemActive).
		WhereEq("environment", env).
		OrderBy("created_at").
		Pluck[uuid.UUID](ctx, "id")
}
