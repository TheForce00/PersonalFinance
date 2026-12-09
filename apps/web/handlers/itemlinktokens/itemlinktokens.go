// Package itemlinktokens starts Plaid Link in update mode, so the user can
// sign in to a bank connection again.
package itemlinktokens

import (
	"go.laravel.com/web"

	"app/banksync"
	"app/handlers/plaidhttp"
	"app/models"
	"app/plaid"
	"app/services"
)

// Store returns an update-mode link_token for an item of the current group.
// Update mode reuses the item, so it uses no Trial slot.
func Store(r *web.Request) *web.Response {
	item, err := models.PlaidItemFromRoute(r, "item")
	if err != nil {
		return web.Fail(err)
	}
	if err := banksync.CanManage(r, &item); err != nil {
		return web.Fail(plaidhttp.Error(r, err))
	}

	token, err := services.From(r).Plaid.CreateLinkToken(r, plaid.LinkTokenRequest{
		UserID:      models.CurrentUser(r).ID.String(),
		AccessToken: item.AccessToken.Value,
	})
	if err != nil {
		return web.Fail(plaidhttp.Error(r, err))
	}

	return web.JSON(map[string]string{"link_token": token})
}
