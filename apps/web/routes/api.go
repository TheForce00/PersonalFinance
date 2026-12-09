package routes

import (
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/handlers/webhooks"
)

func API(route *routing.Router, cfg *config.Config) {
	route.Get("/version", version)

	// Plaid's webhooks are verified by their signed JWT; the api group has no
	// session or CSRF check. Plaid's payloads are a few hundred bytes.
	route.Post("/webhooks/plaid", webhooks.Plaid).
		Name("webhooks.plaid").
		Limits(web.Limits{Body: 64 << 10, Uploads: 64 << 10})
}

func version(*web.Request) *web.Response {
	return web.JSON(map[string]string{"laravel": laravel.Version})
}
