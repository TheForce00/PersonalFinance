package commands

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"strings"
	"uuid"

	"go.laravel.com/console"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/banksync"
	"app/models"
	"app/plaid"
	"app/services"
)

// SyncPlaid syncs Plaid items right away, without the queue. It's an admin
// tool with no current user or group: it goes through every group's items,
// and each item syncs into its own group, as the SyncItem job does.
type SyncPlaid struct {
	item string
}

func (*SyncPlaid) Name() string { return "plaid:sync" }
func (*SyncPlaid) Description() string {
	return "Sync Plaid transactions now for the items of every user group (admin tool)"
}

func (cmd *SyncPlaid) Flags(flags *flag.FlagSet) {
	flags.StringVar(&cmd.item, "item", "", "Sync only the Plaid item with this `ID`")
}

func (cmd *SyncPlaid) Run(ctx context.Context, c *console.Console) error {
	env := services.From(ctx).Plaid.Env()
	if env == "" {
		c.Error(banksync.Message(plaid.ErrNotConfigured))

		return console.Exit(1)
	}

	items, err := cmd.items(ctx, c)
	if err != nil {
		return err
	}
	if len(items) == 0 {
		c.Info("No Plaid items to sync.")

		return nil
	}

	failed := 0
	for _, item := range items {
		if !syncPlaidItem(ctx, c, item, env) {
			failed++
		}
	}
	if failed > 0 {
		c.Errorf("%d of %d items failed to sync.", failed, len(items))

		return console.Exit(1)
	}

	return nil
}

// items returns the item named by --item, or every item.
func (cmd *SyncPlaid) items(ctx context.Context, c *console.Console) ([]models.PlaidItem, error) {
	if cmd.item == "" {
		return model.Query[models.PlaidItem]().OrderBy("created_at").OrderBy("id").Get(ctx)
	}

	id, err := uuid.Parse(cmd.item)
	if err != nil {
		c.Errorf("--item %s is not a valid item ID.", cmd.item)

		return nil, console.Exit(1)
	}
	item, err := model.Find[models.PlaidItem](ctx, id)
	if db.IsNotFound(err) {
		c.Errorf("No Plaid item has the ID %s.", cmd.item)

		return nil, console.Exit(1)
	}
	if err != nil {
		return nil, err
	}

	return []models.PlaidItem{item}, nil
}

// syncPlaidItem syncs one item and prints what happened, reporting false
// when the sync failed.
func syncPlaidItem(ctx context.Context, c *console.Console, item models.PlaidItem, env string) bool {
	name := item.InstitutionName
	switch {
	case item.Environment != env:
		c.Linef("%s: skipped (linked in %s, PLAID_ENV is %s)", name, item.Environment, env)

		return true
	case item.Status != models.ItemActive:
		c.Linef("%s: skipped (status %s)", name, item.Status)

		return true
	}

	result, err := banksync.SyncItem(ctx, item.ID)
	switch {
	case errors.Is(err, banksync.ErrSyncInProgress):
		c.Linef("%s: skipped (already syncing)", name)

		return true
	case err != nil:
		if recordErr := banksync.RecordError(ctx, item.ID, err); recordErr != nil {
			slog.WarnContext(ctx, "recording a Plaid item's sync error failed", "plaid_item_id", item.ID, "error", recordErr)
		}
		c.Errorf("%s: failed (%s)", name, syncFailure(ctx, item.ID, err))

		return false
	}

	c.Linef("%s: added %d, modified %d, removed %d, update status %s",
		name, result.Added, result.Modified, result.Removed, result.UpdateStatus)

	return true
}

// syncFailure describes a failed sync safely: a Plaid error by its type and
// code only, anything else by banksync.Message, with the cause logged.
func syncFailure(ctx context.Context, itemID uuid.UUID, err error) string {
	plaidErr, ok := errors.AsType[*plaid.Error](err)
	switch {
	case ok && plaidErr.Code != "":
		return strings.TrimSpace(plaidErr.Type + " " + plaidErr.Code)
	case ok:
		return fmt.Sprintf("HTTP %d", plaidErr.Status)
	}

	slog.ErrorContext(ctx, "a Plaid item's sync failed", "plaid_item_id", itemID, "error", err)

	return banksync.Message(err)
}
