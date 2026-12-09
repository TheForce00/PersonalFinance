package commands

import (
	"context"
	"flag"
	"log/slog"

	"go.laravel.com/console"

	"app/banksync"
	"app/plaid"
	"app/services"
)

// SandboxResetLoginPlaid puts a Sandbox item into ITEM_LOGIN_REQUIRED, so the
// Reconnect flow can be tried locally. It never touches a Production item.
type SandboxResetLoginPlaid struct {
	item string
}

func (*SandboxResetLoginPlaid) Name() string { return "plaid:sandbox-reset-login" }
func (*SandboxResetLoginPlaid) Description() string {
	return "Make a Sandbox Plaid item require a new login, to try Reconnect (Sandbox only)"
}

func (cmd *SandboxResetLoginPlaid) Flags(flags *flag.FlagSet) {
	flags.StringVar(&cmd.item, "item", "", "The `ID` of the Plaid item to reset")
}

func (cmd *SandboxResetLoginPlaid) Run(ctx context.Context, c *console.Console) error {
	if cmd.item == "" {
		c.Error("Pass the item to reset with --item=<id>.")

		return console.Exit(1)
	}
	item, err := findPlaidItem(ctx, c, cmd.item)
	if err != nil {
		return err
	}

	client := services.From(ctx).Plaid
	if client.Env() != plaid.Sandbox || item.Environment != plaid.Sandbox {
		c.Errorf("Sandbox only: the item was linked in %s and PLAID_ENV is %s.", item.Environment, client.Env())

		return console.Exit(1)
	}

	if err := client.SandboxResetLogin(ctx, item.AccessToken.Value); err != nil {
		slog.ErrorContext(ctx, "resetting a Sandbox item's login failed", "plaid_item_id", item.ID, "error", err)
		c.Errorf("Resetting %s failed: %s", item.InstitutionName, banksync.Message(err))

		return console.Exit(1)
	}

	c.Successf("%s now requires a new login. Click Sync now (or run plaid:sync), then Reconnect.", item.InstitutionName)

	return nil
}
