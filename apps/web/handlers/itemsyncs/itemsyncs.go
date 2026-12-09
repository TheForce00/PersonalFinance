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

// Store queues a sync of an item of the current group. An item that can't
// sync, such as one that needs Reconnect, gets an error toast instead.
func Store(r *web.Request) *web.Response {
	item, err := models.PlaidItemFromRoute(r, "item")
	if err != nil {
		return web.Fail(err)
	}

	if err := banksync.CanSync(r, &item); err != nil {
		inertia.Flash(r, "error", banksync.Message(err))

		return web.RedirectRoute("accounts")
	}

	if _, err := queue.Dispatch(r, jobs.SyncItem{PlaidItemID: item.ID}); err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "success", "Sync started for "+item.InstitutionName+".")

	return web.RedirectRoute("accounts")
}
