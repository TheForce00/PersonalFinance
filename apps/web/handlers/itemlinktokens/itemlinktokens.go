// Package itemlinktokens starts Plaid Link in update mode, so the user can
// sign in to a bank connection again.
package itemlinktokens

import (
	"net/http"

	"go.laravel.com/web"

	"app/banksync"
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
	if item.Status == models.ItemRemoved {
		return web.Abortf(http.StatusConflict, "This connection was removed. Link the bank again to use it.")
	}
	if err := banksync.CheckEnvironment(r, &item); err != nil {
		return web.Fail(banksync.HTTPError(r, err))
	}

	token, err := services.From(r).Plaid.CreateLinkToken(r, plaid.LinkTokenRequest{
		UserID:      models.CurrentUser(r).ID.String(),
		AccessToken: item.AccessToken.Value,
	})
	if err != nil {
		return web.Fail(banksync.HTTPError(r, err))
	}

	return web.JSON(map[string]string{"link_token": token})
}
