// Package sessions logs users in and out.
package sessions

import (
	"errors"
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/rate"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/models"
)

// loginLimit allows five failed logins per minute for each email + IP pair.
var loginLimit = rate.PerMinute(5)

// LoginForm is the login page's form.
type LoginForm struct {
	Email    string `json:"email" transform:"lowercase"`
	Password string `json:"password"`
	Remember bool   `json:"remember"`
}

func (f *LoginForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Email, rule.Required, rule.Email),
		rule.Field(&f.Password, rule.Required),
	)
}

// Create shows the login page.
func Create(r *web.Request) *web.Response {
	return inertia.Render("Auth/Login")
}

// Store logs the user in. Only failed attempts count toward the rate limit,
// and a successful login clears it.
func Store(r *web.Request) *web.Response {
	form, err := r.Validate[LoginForm]()
	if err != nil {
		return web.Fail(err)
	}

	key := "login:" + strings.ToLower(form.Email) + "|" + r.IP()

	if _, err := rate.Check(r, key, loginLimit); err != nil {
		if tooMany, ok := errors.AsType[*rate.TooManyAttemptsError](err); ok {
			return web.Fail(tooMany.On("email", "Too many login attempts. Please try again in :seconds seconds."))
		}

		return web.Fail(err)
	}

	if err := auth.Attempt(r, form.Email, form.Password, form.Remember); err != nil {
		if hitErr := rate.Hit(r, key, loginLimit); hitErr != nil {
			return web.Fail(hitErr)
		}

		return web.Fail(err)
	}

	if err := rate.Clear(r, key); err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "success", "Welcome back, "+models.CurrentUser(r).Name+".")

	return auth.RedirectIntendedRoute("dashboard")
}

// Destroy logs the user out, invalidating the session and "remember me"
// cookies, and clears Inertia's encrypted history.
func Destroy(r *web.Request) *web.Response {
	if err := auth.Logout(r); err != nil {
		return web.Fail(err)
	}

	inertia.ClearHistory(r)
	// Flash after Logout: Logout empties the session.
	inertia.Flash(r, "success", "You have been logged out.")

	return web.RedirectRoute("login")
}
