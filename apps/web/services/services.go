package services

import (
	"context"

	laravel "go.laravel.com"
	"go.laravel.com/config"

	"app/plaid"
)

type Services struct {
	Plaid *plaid.Client
}

func New(env *config.Env, app *laravel.App) Services {
	return Services{
		Plaid: plaid.NewClient(plaid.Config{
			Env:              env.String("PLAID_ENV", plaid.Sandbox),
			ClientID:         env.String("PLAID_CLIENT_ID", ""),
			SandboxSecret:    env.String("PLAID_SANDBOX_SECRET", ""),
			ProductionSecret: env.String("PLAID_PRODUCTION_SECRET", ""),
			WebhookURL:       env.String("PLAID_WEBHOOK_URL", ""),
		}),
	}
}

func From(ctx context.Context) *Services {
	return laravel.ServicesOf[*Services](ctx)
}
