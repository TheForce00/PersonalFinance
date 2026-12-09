package plaid

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"

	"go.laravel.com/numeric"
)

// Transaction is a Plaid transaction. Amount keeps Plaid's sign (positive is
// money out) and is decoded from the JSON number's text, never a float64.
// Raw is the transaction's JSON as Plaid sent it.
type Transaction struct {
	TransactionID        string          `json:"transaction_id"`
	AccountID            string          `json:"account_id"`
	PendingTransactionID string          `json:"pending_transaction_id"`
	Name                 string          `json:"name"`
	MerchantName         string          `json:"merchant_name"`
	ISOCurrencyCode      string          `json:"iso_currency_code"`
	Date                 string          `json:"date"`
	AuthorizedDate       string          `json:"authorized_date"`
	Amount               numeric.Decimal `json:"amount"`
	Pending              bool            `json:"pending"`
	Category             PFC             `json:"personal_finance_category"`
	Raw                  jsontext.Value  `json:"-"`
}

// PFC is Plaid's personal finance category.
type PFC struct {
	Primary         string `json:"primary"`
	Detailed        string `json:"detailed"`
	ConfidenceLevel string `json:"confidence_level"`
}

type RemovedTransaction struct {
	TransactionID string `json:"transaction_id"`
	AccountID     string `json:"account_id"`
}

// SyncPage is one page of /transactions/sync. Keep calling with NextCursor
// while HasMore is true.
type SyncPage struct {
	Added        []Transaction
	Modified     []Transaction
	Removed      []RemovedTransaction
	Accounts     []Account
	NextCursor   string
	HasMore      bool
	UpdateStatus string
}

// SyncTransactions returns the changes since cursor, or the full history
// when cursor is empty.
func (c *Client) SyncTransactions(ctx context.Context, accessToken, cursor string) (SyncPage, error) {
	body := struct {
		AccessToken string `json:"access_token"`
		Cursor      string `json:"cursor,omitzero"`
		Count       int    `json:"count"`
	}{accessToken, cursor, 500}

	var res struct {
		Added        []jsontext.Value     `json:"added"`
		Modified     []jsontext.Value     `json:"modified"`
		Removed      []RemovedTransaction `json:"removed"`
		Accounts     []accountJSON        `json:"accounts"`
		NextCursor   string               `json:"next_cursor"`
		HasMore      bool                 `json:"has_more"`
		UpdateStatus string               `json:"transactions_update_status"`
	}
	if err := c.post(ctx, "/transactions/sync", body, &res); err != nil {
		return SyncPage{}, err
	}

	added, err := transactions(res.Added)
	if err != nil {
		return SyncPage{}, err
	}
	modified, err := transactions(res.Modified)
	if err != nil {
		return SyncPage{}, err
	}

	return SyncPage{
		Added:        added,
		Modified:     modified,
		Removed:      res.Removed,
		Accounts:     accounts(res.Accounts),
		NextCursor:   res.NextCursor,
		HasMore:      res.HasMore,
		UpdateStatus: res.UpdateStatus,
	}, nil
}

func transactions(raw []jsontext.Value) ([]Transaction, error) {
	list := make([]Transaction, len(raw))
	for i, value := range raw {
		if err := json.Unmarshal(value, &list[i]); err != nil {
			return nil, err
		}
		list[i].Raw = value
	}

	return list, nil
}
