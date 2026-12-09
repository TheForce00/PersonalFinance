package plaid

import "context"

// Exchange is the result of exchanging a Link public_token.
type Exchange struct {
	AccessToken string `json:"access_token"`
	ItemID      string `json:"item_id"`
}

// Item is a connection to one institution. Error is set while Plaid reports
// a problem with the item, such as ITEM_LOGIN_REQUIRED.
type Item struct {
	ItemID          string `json:"item_id"`
	InstitutionID   string `json:"institution_id"`
	InstitutionName string `json:"institution_name"`
	Error           *Error `json:"error"`
}

type accessTokenBody struct {
	AccessToken string `json:"access_token"`
}

// ExchangePublicToken trades Link's public_token for an access token.
func (c *Client) ExchangePublicToken(ctx context.Context, publicToken string) (Exchange, error) {
	body := struct {
		PublicToken string `json:"public_token"`
	}{publicToken}

	var exchange Exchange
	if err := c.post(ctx, "/item/public_token/exchange", body, &exchange); err != nil {
		return Exchange{}, err
	}

	return exchange, nil
}

// GetItem returns the item's institution and status.
func (c *Client) GetItem(ctx context.Context, accessToken string) (Item, error) {
	var res struct {
		Item Item `json:"item"`
	}
	if err := c.post(ctx, "/item/get", accessTokenBody{accessToken}, &res); err != nil {
		return Item{}, err
	}

	return res.Item, nil
}

// RemoveItem invalidates the access token. Plaid doesn't free the item's
// billing slot.
func (c *Client) RemoveItem(ctx context.Context, accessToken string) error {
	return c.post(ctx, "/item/remove", accessTokenBody{accessToken}, nil)
}
