package models

import (
	"encoding/json/jsontext"
	"time"
	"uuid"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/numeric"
)

// What set a transaction's category. Sync never changes a manual category.
const (
	CategorySourcePlaid  = "plaid"
	CategorySourceRule   = "rule"
	CategorySourceManual = "manual"
)

// Transaction is a bank transaction. Amount keeps Plaid's sign: positive is
// money out. CategoryID is nil until the transaction is categorized, and Raw
// holds Plaid's payload for Plaid transactions.
type Transaction struct {
	ID                      uuid.UUID                `json:"id"`
	UserGroupID             uuid.UUID                `json:"user_group_id"`
	AccountID               uuid.UUID                `json:"account_id"`
	Source                  string                   `json:"source"`
	PlaidTransactionID      *string                  `json:"plaid_transaction_id"`
	PendingTransactionID    *string                  `json:"pending_transaction_id"`
	Pending                 bool                     `json:"pending" db:",default"`
	Amount                  numeric.Decimal          `json:"amount"`
	ISOCurrencyCode         string                   `json:"iso_currency_code"`
	Date                    date.Date                `json:"date"`
	AuthorizedDate          *date.Date               `json:"authorized_date"`
	Name                    string                   `json:"name"`
	MerchantName            *string                  `json:"merchant_name"`
	PlaidCategoryPrimary    string                   `json:"plaid_category_primary"`
	PlaidCategoryDetailed   string                   `json:"plaid_category_detailed"`
	PlaidCategoryConfidence string                   `json:"plaid_category_confidence"`
	CategoryID              *uuid.UUID               `json:"category_id"`
	CategorySource          string                   `json:"category_source" db:",default"`
	Notes                   *string                  `json:"notes"`
	Raw                     *db.JSON[jsontext.Value] `json:"-"`
	CreatedAt               time.Time                `json:"created_at"`
	UpdatedAt               time.Time                `json:"updated_at"`

	Account  *Account  `json:"account,omitzero" model:"belongs_to"`
	Category *Category `json:"category,omitzero" model:"belongs_to"`
}
