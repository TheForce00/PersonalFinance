package routes

import (
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/handlers/acceptances"
	"app/handlers/accounts"
	"app/handlers/dashboard"
	"app/handlers/hiddenaccounts"
	"app/handlers/invitations"
	"app/handlers/itemlinktokens"
	"app/handlers/itemsyncs"
	"app/handlers/linktokens"
	"app/handlers/members"
	"app/handlers/plaiditems"
	"app/handlers/reconnections"
	"app/handlers/sessions"
	"app/handlers/transactions"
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

		route.Get("/accounts", accounts.Index).Name("accounts")
		route.Patch("/accounts/{account}/hidden", hiddenaccounts.Update).Name("accounts.hidden")

		route.Get("/transactions", transactions.Index).Name("transactions")

		route.Post("/plaid/link-token", linktokens.Store).Name("plaid.link-token")
		route.Post("/plaid/items", plaiditems.Store).Name("plaid.items.store")
		route.Delete("/plaid/items/{item}", plaiditems.Destroy).Name("plaid.items.destroy")
		route.Post("/plaid/items/{item}/link-token", itemlinktokens.Store).Name("plaid.items.link-token")
		route.Post("/plaid/items/{item}/reconnected", reconnections.Store).Name("plaid.items.reconnected")
		route.Post("/plaid/items/{item}/sync", itemsyncs.Store).Name("plaid.items.sync")
	})

	route.Fallback(func(*web.Request) *web.Response {
		return web.Abort(http.StatusNotFound)
	})
}
