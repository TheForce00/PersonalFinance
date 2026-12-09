package models

import (
	"time"
	"uuid"

	"go.laravel.com/model"
	"go.laravel.com/numeric"
)

// Sources of accounts and transactions.
const (
	SourcePlaid  = "plaid"
	SourceManual = "manual"
	SourceImport = "import"
)

// Account is a bank account, linked through a Plaid item or added by hand.
// Balances are nil when the institution doesn't report them.
type Account struct {
	ID               uuid.UUID        `json:"id"`
	UserGroupID      uuid.UUID        `json:"user_group_id"`
	UserID           uuid.UUID        `json:"user_id"`
	Source           string           `json:"source"`
	PlaidItemID      *uuid.UUID       `json:"plaid_item_id"`
	PlaidAccountID   *string          `json:"plaid_account_id"`
	Name             string           `json:"name"`
	OfficialName     string           `json:"official_name"`
	Mask             string           `json:"mask"`
	Type             string           `json:"type"`
	Subtype          string           `json:"subtype"`
	CurrentBalance   *numeric.Decimal `json:"current_balance"`
	AvailableBalance *numeric.Decimal `json:"available_balance"`
	CreditLimit      *numeric.Decimal `json:"credit_limit"`
	ISOCurrencyCode  string           `json:"iso_currency_code"`
	Hidden           bool             `json:"hidden" db:",default"`
	CreatedAt        time.Time        `json:"created_at"`
	UpdatedAt        time.Time        `json:"updated_at"`

	PlaidItem *PlaidItem `json:"plaid_item,omitzero" model:"belongs_to"`
}

// AccountFromRoute loads the account named by the route parameter param from
// the current user's group. Another group's account, or a malformed ID, is
// not found (404).
func AccountFromRoute(r model.Request, param string) (Account, error) {
	groupID, err := CurrentGroupID(r)
	if err != nil {
		return Account{}, err
	}

	return model.Query[Account]().WhereEq("user_group_id", groupID).FromRoute(r, param)
}
