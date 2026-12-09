// Package reconnections finishes Plaid Link's update mode, after the user
// signed in to a bank connection again.
package reconnections

import (
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/queue"
	"go.laravel.com/web"

	"app/banksync"
	"app/jobs"
	"app/models"
)

// Store marks an item of the current group active again and syncs it.
// Update mode keeps the item and its access token, so there is nothing to
// exchange.
func Store(r *web.Request) *web.Response {
	item, err := models.PlaidItemFromRoute(r, "item")
	if err != nil {
		return web.Fail(err)
	}
	if item.Status == models.ItemRemoved {
		inertia.Flash(r, "error", "This connection was removed. Link the bank again to use it.")

		return web.RedirectRoute("accounts")
	}
	if err := banksync.CheckEnvironment(r, &item); err != nil {
		inertia.Flash(r, "error", banksync.Message(err))

		return web.RedirectRoute("accounts")
	}

	if err := model.Update(r, &item, db.Values{"status": models.ItemActive, "last_error": nil, "warning": nil, "warning_at": nil}); err != nil {
		return web.Fail(err)
	}

	if _, err := queue.Dispatch(r, jobs.SyncItem{PlaidItemID: item.ID}); err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "success", "Reconnected "+item.InstitutionName+". Syncing now.")

	return web.RedirectRoute("accounts")
}
