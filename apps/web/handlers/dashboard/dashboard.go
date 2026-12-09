// Package dashboard serves the logged-in user's home page.
package dashboard

import (
	"go.laravel.com/inertia"
	"go.laravel.com/web"
)

// Show renders the dashboard. The user comes from the shared auth.user prop.
func Show(r *web.Request) *web.Response {
	return inertia.Render("Dashboard")
}
