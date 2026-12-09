package plaid

import (
	"context"
	"errors"
)

// ErrNotSandbox is returned by the Sandbox-only calls when the client runs
// against another Plaid environment.
var ErrNotSandbox = errors.New("plaid: this call only works in the sandbox environment")

// SandboxResetLogin puts a Sandbox item into ITEM_LOGIN_REQUIRED, so the
// Reconnect flow can be tried. It refuses to run outside Sandbox, before
// anything is sent.
func (c *Client) SandboxResetLogin(ctx context.Context, accessToken string) error {
	if c.Env() != Sandbox {
		return ErrNotSandbox
	}

	return c.post(ctx, "/sandbox/item/reset_login", accessTokenBody{accessToken}, nil)
}
