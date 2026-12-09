package plaid

import (
	"context"

	"go.laravel.com/numeric"
)

// Account is a bank account of an item. Balances are nil when the
// institution doesn't report them.
type Account struct {
	AccountID       string
	Name            string
	OfficialName    string
	Mask            string
	Type            string
	Subtype         string
	ISOCurrencyCode string
	Current         *numeric.Decimal
	Available       *numeric.Decimal
	Limit           *numeric.Decimal
}

// accountJSON is Plaid's account shape, with balances nested.
type accountJSON struct {
	AccountID    string `json:"account_id"`
	Name         string `json:"name"`
	OfficialName string `json:"official_name"`
	Mask         string `json:"mask"`
	Type         string `json:"type"`
	Subtype      string `json:"subtype"`
	Balances     struct {
		Current         *numeric.Decimal `json:"current"`
		Available       *numeric.Decimal `json:"available"`
		Limit           *numeric.Decimal `json:"limit"`
		ISOCurrencyCode string           `json:"iso_currency_code"`
	} `json:"balances"`
}

func (a accountJSON) account() Account {
	return Account{
		AccountID:       a.AccountID,
		Name:            a.Name,
		OfficialName:    a.OfficialName,
		Mask:            a.Mask,
		Type:            a.Type,
		Subtype:         a.Subtype,
		ISOCurrencyCode: a.Balances.ISOCurrencyCode,
		Current:         a.Balances.Current,
		Available:       a.Balances.Available,
		Limit:           a.Balances.Limit,
	}
}

func accounts(raw []accountJSON) []Account {
	list := make([]Account, len(raw))
	for i, a := range raw {
		list[i] = a.account()
	}

	return list
}

// GetAccounts returns the item's accounts with Plaid's cached balances.
func (c *Client) GetAccounts(ctx context.Context, accessToken string) ([]Account, error) {
	var res struct {
		Accounts []accountJSON `json:"accounts"`
	}
	if err := c.post(ctx, "/accounts/get", accessTokenBody{accessToken}, &res); err != nil {
		return nil, err
	}

	return accounts(res.Accounts), nil
}
