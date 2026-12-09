// Package plaidhttp turns the errors of bank connection actions into HTTP
// errors, for the handlers that answer Plaid Link's JSON requests.
package plaidhttp

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"go.laravel.com/web"

	"app/banksync"
	"app/plaid"
)

// Error turns err into an error for web.Fail that carries
// banksync.Message(err): 503 when Plaid isn't configured, 409 for an item
// the app can't act on (removed, or of the other Plaid environment), and 502
// for a failed Plaid call, whose cause is logged here since the response
// never includes it.
func Error(ctx context.Context, err error) error {
	if errors.Is(err, plaid.ErrNotConfigured) {
		return web.Errorf(http.StatusServiceUnavailable, "%s", banksync.Message(err))
	}
	if _, ok := errors.AsType[*banksync.OtherEnvironmentError](err); ok || errors.Is(err, banksync.ErrItemRemoved) {
		return web.Errorf(http.StatusConflict, "%s", banksync.Message(err))
	}

	slog.WarnContext(ctx, "a Plaid call failed", "error", err)

	return web.Errorf(http.StatusBadGateway, "%s", banksync.Message(err))
}
