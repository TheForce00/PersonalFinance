package tests

import (
	"testing"

	"go.laravel.com/laraveltest"

	"app/bootstrap"
)

func New(t testing.TB, with ...laraveltest.Option) *laraveltest.Client {
	with = append([]laraveltest.Option{
		laraveltest.Env(map[string]string{
			"APP_ENV":              "testing",
			"APP_DEBUG":            "true",
			"BCRYPT_ROUNDS":        "4",
			"BROADCAST_CONNECTION": "discard",
			"CACHE_STORE":          "memory",
			"FEATURE_STORE":        "memory",
			"INERTIA_SSR":          "false",
			"MAIL_MAILER":          "log",
			"OTEL_SDK_DISABLED":    "true",
			// Invented credentials, so tests never use the developer's .env
			// values and a request that escapes a fake can't authenticate.
			"PLAID_ENV":               "sandbox",
			"PLAID_CLIENT_ID":         "test-client-id",
			"PLAID_SANDBOX_SECRET":    "test-sandbox-secret",
			"PLAID_PRODUCTION_SECRET": "test-production-secret",
			"PLAID_WEBHOOK_URL":       "",
			"QUEUE_CONNECTION":        "sync",
			"SEARCH_ENGINE":           "database",
			"SESSION_DRIVER":          "memory",
			"SMS_SENDER":              "log",
			"WORKFLOW_STORE":          "memory",
		}),
		laraveltest.RefreshDatabase,
	}, with...)

	return laraveltest.New(t, bootstrap.Options(), with...)
}
