// Package plaiditems saves the bank connections made with Plaid Link and
// removes them.
package plaiditems

import (
	"log/slog"

	"go.laravel.com/inertia"
	"go.laravel.com/queue"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/banksync"
	"app/jobs"
	"app/models"
)

// LinkForm is what Plaid Link's onSuccess hands the page. Link may report no
// institution, and by then the item already exists at Plaid, so only the
// public token is required.
type LinkForm struct {
	PublicToken     string `json:"public_token"`
	InstitutionID   string `json:"institution_id"`
	InstitutionName string `json:"institution_name"`
}

func (f *LinkForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.PublicToken, rule.Required, rule.Max(255)),
		rule.Field(&f.InstitutionID, rule.Max(255)),
		rule.Field(&f.InstitutionName, rule.Max(255)),
	)
}

// Store exchanges the public token, saves the item in the current group and
// queues its first sync.
func Store(r *web.Request) *web.Response {
	groupID, err := models.CurrentGroupID(r)
	if err != nil {
		return web.Fail(err)
	}

	form, err := r.Validate[LinkForm]()
	if err != nil {
		return web.Fail(err)
	}

	item, err := banksync.Link(r, models.CurrentUser(r), groupID, form.PublicToken, banksync.Institution{
		ID:   form.InstitutionID,
		Name: form.InstitutionName,
	})
	if err != nil {
		return failed(r, "linking a Plaid item failed", err)
	}

	// The item is saved by now, so a failure here must not look like a failed
	// link: linking again would use another Trial slot. The schedule picks the
	// item up.
	if _, err := queue.Dispatch(r, jobs.SyncItem{PlaidItemID: item.ID}); err != nil {
		slog.WarnContext(r, "queueing a new Plaid item's first sync failed", "plaid_item_id", item.ID, "error", err)
		inertia.Flash(r, "success", "Linked "+item.InstitutionName+". The first import will start on the next scheduled sync.")

		return web.RedirectRoute("accounts")
	}

	inertia.Flash(r, "success", "Linked "+item.InstitutionName+". Importing up to 2 years of history — this can take a while.")

	return web.RedirectRoute("accounts")
}

// Destroy removes an item of the current group at Plaid and marks it
// removed. Plaid doesn't give the Trial slot back.
func Destroy(r *web.Request) *web.Response {
	item, err := models.PlaidItemFromRoute(r, "item")
	if err != nil {
		return web.Fail(err)
	}

	if err := banksync.Remove(r, &item); err != nil {
		return failed(r, "removing a Plaid item failed", err)
	}

	inertia.Flash(r, "success", item.InstitutionName+" removed.")

	return web.RedirectRoute("accounts")
}

func failed(r *web.Request, what string, err error) *web.Response {
	slog.WarnContext(r, what, "error", err)
	inertia.Flash(r, "error", banksync.Message(err))

	return web.RedirectRoute("accounts")
}
