// Package hiddenaccounts hides an account from the app's lists and totals, or
// shows it again.
package hiddenaccounts

import (
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/models"
)

type HiddenForm struct {
	Hidden *bool `json:"hidden"`
}

func (f *HiddenForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Hidden, rule.Required),
	)
}

// Update sets whether an account of the current group is hidden.
func Update(r *web.Request) *web.Response {
	account, err := models.AccountFromRoute(r, "account")
	if err != nil {
		return web.Fail(err)
	}

	form, err := r.Validate[HiddenForm]()
	if err != nil {
		return web.Fail(err)
	}

	if err := model.Update(r, &account, db.Values{"hidden": *form.Hidden}); err != nil {
		return web.Fail(err)
	}

	if account.Hidden {
		inertia.Flash(r, "success", "Account hidden.")
	} else {
		inertia.Flash(r, "success", "Account shown.")
	}

	return web.RedirectRoute("accounts")
}
