package routes

import (
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/handlers/acceptances"
	"app/handlers/dashboard"
	"app/handlers/invitations"
	"app/handlers/members"
	"app/handlers/sessions"
)

func Web(route *routing.Router, cfg *config.Config) {
	route.Middleware(auth.RedirectIfAuthenticated{}).Group(func(route *routing.Router) {
		route.Get("/login", sessions.Create).Name("login")
		route.Post("/login", sessions.Store)

		route.Get("/invitations/accept/{token}", acceptances.Create).Name("invitations.accept")
		route.Post("/invitations/accept/{token}", acceptances.Store)
	})

	// Every app page lives in this group: later tasks add their routes here.
	route.Middleware(auth.Authenticate{}).Group(func(route *routing.Router) {
		route.Get("/", dashboard.Show).Name("dashboard")
		route.Post("/logout", sessions.Destroy).Name("logout")

		route.Get("/members", members.Index).Name("members")
		route.Post("/invitations", invitations.Store).Name("invitations.store")
		route.Delete("/invitations/{invitation}", invitations.Destroy).Name("invitations.destroy")
	})

	route.Fallback(func(*web.Request) *web.Response {
		return web.Abort(http.StatusNotFound)
	})
}
