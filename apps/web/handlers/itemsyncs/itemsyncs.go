// Package itemsyncs starts a sync of one bank connection on request ("Sync
// now").
package itemsyncs

import (
	"go.laravel.com/inertia"
	"go.laravel.com/queue"
	"go.laravel.com/web"

	"app/banksync"
	"app/jobs"
	"app/models"
)

// Store queues a sync of an item of the current group.
func Store(r *web.Request) *web.Response {
	item, err := models.PlaidItemFromRoute(r, "item")
	if err != nil {
		return web.Fail(err)
	}

	switch item.Status {
	case models.ItemRemoved:
		inertia.Flash(r, "error", "This connection was removed. Link the bank again to use it.")

		return web.RedirectRoute("accounts")
	case models.ItemLoginRequired:
		inertia.Flash(r, "error", item.InstitutionName+" needs you to sign in again. Use Reconnect first.")

		return web.RedirectRoute("accounts")
	}
	if err := banksync.CheckEnvironment(r, &item); err != nil {
		inertia.Flash(r, "error", banksync.Message(err))

		return web.RedirectRoute("accounts")
	}

	if _, err := queue.Dispatch(r, jobs.SyncItem{PlaidItemID: item.ID}); err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "success", "Sync started for "+item.InstitutionName+".")

	return web.RedirectRoute("accounts")
}
