package plaid

import "context"

// LinkTokenRequest describes a Link session. UserID is the app user's UUID
// string (no PII). Setting AccessToken starts update mode for that item.
type LinkTokenRequest struct {
	UserID      string
	AccessToken string
}

type linkUser struct {
	ClientUserID string `json:"client_user_id"`
}

type linkTransactions struct {
	DaysRequested int `json:"days_requested"`
}

type linkTokenBody struct {
	ClientName   string            `json:"client_name"`
	Language     string            `json:"language"`
	CountryCodes []string          `json:"country_codes"`
	User         linkUser          `json:"user"`
	Products     []string          `json:"products,omitzero"`
	Transactions *linkTransactions `json:"transactions,omitzero"`
	AccessToken  string            `json:"access_token,omitzero"`
	Webhook      string            `json:"webhook,omitzero"`
}

// CreateLinkToken returns a link_token for Plaid Link. In update mode Plaid
// rejects products, so they're sent only when linking a new item.
func (c *Client) CreateLinkToken(ctx context.Context, req LinkTokenRequest) (string, error) {
	body := linkTokenBody{
		ClientName:   "PersonalFinance",
		Language:     "en",
		CountryCodes: []string{"US"},
		User:         linkUser{ClientUserID: req.UserID},
		AccessToken:  req.AccessToken,
		Webhook:      c.webhookURL,
	}
	if req.AccessToken == "" {
		body.Products = []string{"transactions"}
		body.Transactions = &linkTransactions{DaysRequested: 730}
	}

	var res struct {
		LinkToken string `json:"link_token"`
	}
	if err := c.post(ctx, "/link/token/create", body, &res); err != nil {
		return "", err
	}

	return res.LinkToken, nil
}
