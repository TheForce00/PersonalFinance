// Package linktokens starts Plaid Link for a new bank connection.
package linktokens

import (
	"go.laravel.com/web"

	"app/banksync"
	"app/handlers/plaidhttp"
	"app/models"
	"app/plaid"
	"app/services"
)

// Store returns a link_token for Plaid Link as JSON. In production it refuses
// once every Trial slot is used, before anything is sent to Plaid.
func Store(r *web.Request) *web.Response {
	client := services.From(r).Plaid

	if client.Env() == plaid.Production {
		used, err := banksync.SlotsUsed(r)
		if err != nil {
			return web.Fail(err)
		}
		if used >= banksync.TrialLimit {
			return web.Invalid("slots", "All 10 Plaid Trial connections are used. Linking another bank needs a paid Plaid plan.")
		}
	}

	token, err := client.CreateLinkToken(r, plaid.LinkTokenRequest{UserID: models.CurrentUser(r).ID.String()})
	if err != nil {
		return web.Fail(plaidhttp.Error(r, err))
	}

	return web.JSON(map[string]string{"link_token": token})
}
