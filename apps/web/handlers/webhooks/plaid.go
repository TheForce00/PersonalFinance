// Package webhooks receives webhooks from outside services. Their routes have
// no session and no CSRF check: each one verifies its sender instead.
package webhooks

import (
	"context"
	"encoding/json/v2"
	"io"
	"log/slog"
	"net/http"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queue"
	"go.laravel.com/web"

	"app/banksync"
	"app/jobs"
	"app/models"
	"app/plaid"
	"app/services"
)

// plaidWebhook holds the fields of a Plaid webhook the app acts on.
type plaidWebhook struct {
	Type   string       `json:"webhook_type"`
	Code   string       `json:"webhook_code"`
	ItemID string       `json:"item_id"`
	Error  *plaid.Error `json:"error"`
}

// Plaid verifies a webhook from Plaid and acts on it. It only updates the
// item and queues work, so Plaid gets its answer quickly. Webhooks for items
// the app doesn't manage, and types it doesn't handle, are acknowledged and
// ignored.
func Plaid(r *web.Request) *web.Response {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return web.Fail(err)
	}
	if err := services.From(r).Plaid.VerifyWebhook(r, r.Header.Get("Plaid-Verification"), body); err != nil {
		slog.WarnContext(r, "rejected a Plaid webhook", "error", err)

		return web.Abort(http.StatusUnauthorized)
	}

	var hook plaidWebhook
	if err := json.Unmarshal(body, &hook); err != nil {
		return web.Fail(err)
	}

	item, ok, err := webhookItem(r, hook)
	if err != nil {
		return web.Fail(err)
	}
	if ok {
		if err := handle(r, &item, hook); err != nil {
			return web.Fail(err)
		}
	}

	return web.JSON(map[string]bool{"received": true})
}

// webhookItem finds the item a webhook is about. Plaid names it by its own
// item ID, which is unique across groups. Removed items and items of the
// other Plaid environment are left alone.
func webhookItem(ctx context.Context, hook plaidWebhook) (models.PlaidItem, bool, error) {
	if hook.ItemID == "" {
		return models.PlaidItem{}, false, nil
	}

	item, err := model.Query[models.PlaidItem]().WhereEq("item_id", hook.ItemID).First(ctx)
	if db.IsNotFound(err) {
		slog.InfoContext(ctx, "ignoring a Plaid webhook for an unknown item", "type", hook.Type, "code", hook.Code)

		return models.PlaidItem{}, false, nil
	}
	if err != nil {
		return models.PlaidItem{}, false, err
	}
	if item.Status == models.ItemRemoved {
		return models.PlaidItem{}, false, nil
	}
	if err := banksync.CheckEnvironment(ctx, &item); err != nil {
		slog.InfoContext(ctx, "ignoring a Plaid webhook for an item of another environment",
			"plaid_item_id", item.ID, "environment", item.Environment, "error", err)

		return models.PlaidItem{}, false, nil
	}

	return item, true, nil
}

func handle(ctx context.Context, item *models.PlaidItem, hook plaidWebhook) error {
	switch hook.Type + "/" + hook.Code {
	case "TRANSACTIONS/SYNC_UPDATES_AVAILABLE":
		return dispatchSync(ctx, item)
	case "ITEM/ERROR":
		code := hook.Code
		if hook.Error != nil && hook.Error.Code != "" {
			code = hook.Error.Code
		}
		status := models.ItemError
		if code == "ITEM_LOGIN_REQUIRED" {
			status = models.ItemLoginRequired
		}

		return model.Update(ctx, item, db.Values{"status": status, "last_error": code})
	case "ITEM/PENDING_EXPIRATION", "ITEM/PENDING_DISCONNECT", "ITEM/USER_ACCOUNT_REVOKED":
		// Advisory: the item still syncs, so its status stays. The warning has
		// its own column because every successful sync clears last_error.
		return model.Update(ctx, item, db.Values{"warning": hook.Code, "warning_at": date.Now(ctx)})
	case "ITEM/USER_PERMISSION_REVOKED":
		return model.Update(ctx, item, db.Values{"status": models.ItemError, "last_error": hook.Code})
	case "ITEM/LOGIN_REPAIRED":
		if err := model.Update(ctx, item, db.Values{"status": models.ItemActive, "last_error": nil, "warning": nil, "warning_at": nil}); err != nil {
			return err
		}

		return dispatchSync(ctx, item)
	}

	slog.InfoContext(ctx, "ignoring an unhandled Plaid webhook", "type", hook.Type, "code", hook.Code, "plaid_item_id", item.ID)

	return nil
}

func dispatchSync(ctx context.Context, item *models.PlaidItem) error {
	_, err := queue.Dispatch(ctx, jobs.SyncItem{PlaidItemID: item.ID})

	return err
}
