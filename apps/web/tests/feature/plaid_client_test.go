package feature_test

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"net/http"
	"strings"
	"testing"

	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"

	"app/plaid"
	"app/services"
	"app/tests"
)

// Invented values; tests.New sets PLAID_CLIENT_ID and the secrets to these.
const (
	testPlaidClientID         = "test-client-id"
	testPlaidSandboxSecret    = "test-sandbox-secret"
	testPlaidProductionSecret = "test-production-secret"
	testAccessToken           = "access-sandbox-11111111-2222-3333-4444-555555555555"
	testUserID                = "0193b7a0-7c3e-7d2a-9f1b-3c4d5e6f7a8b"
)

// newPlaid returns a test client with an HTTP fake that blocks stray requests,
// and the Plaid client that services.New built from the test environment
// merged with env.
func newPlaid(t *testing.T, env map[string]string) (*httpclienttest.Fake, *laraveltest.Client, *plaid.Client) {
	t.Helper()

	client := tests.New(t, laraveltest.Env(env))
	fake := httpclienttest.New(client).PreventStrayRequests()

	return fake, client, services.From(client.Context()).Plaid
}

func TestCreateLinkTokenRequestBody(t *testing.T) {
	fake, client, p := newPlaid(t, nil)
	fake.Respond("sandbox.plaid.com/link/token/create", httpclienttest.JSON(map[string]any{
		"link_token": "link-sandbox-abc", "expiration": "2026-12-09T12:00:00Z", "request_id": "req-1",
	}))

	token, err := p.CreateLinkToken(client.Context(), plaid.LinkTokenRequest{UserID: testUserID})
	if err != nil {
		t.Fatal(err)
	}
	if token != "link-sandbox-abc" {
		t.Errorf("link token = %q", token)
	}

	fake.AssertSentCount(1)
	fake.AssertSent(func(req *httpclienttest.Request) bool {
		if req.Method != http.MethodPost || req.URL != "https://sandbox.plaid.com/link/token/create" ||
			!req.HasHeader("PLAID-CLIENT-ID", testPlaidClientID) ||
			!req.HasHeader("PLAID-SECRET", testPlaidSandboxSecret) {
			return false
		}

		body, err := req.JSON[struct {
			Products     []string       `json:"products"`
			Transactions map[string]any `json:"transactions"`
			CountryCodes []string       `json:"country_codes"`
			Language     string         `json:"language"`
			ClientName   string         `json:"client_name"`
			User         struct {
				ClientUserID string `json:"client_user_id"`
			} `json:"user"`
		}]()
		if err != nil {
			t.Fatal(err)
		}
		data := req.Data()
		_, redirect := data["redirect_uri"]
		_, webhook := data["webhook"]
		_, accessToken := data["access_token"]

		return len(body.Products) == 1 && body.Products[0] == "transactions" &&
			body.Transactions["days_requested"] == float64(730) &&
			len(body.CountryCodes) == 1 && body.CountryCodes[0] == "US" &&
			body.Language == "en" &&
			body.ClientName == "PersonalFinance" &&
			body.User.ClientUserID == testUserID &&
			!redirect && !webhook && !accessToken
	})
}

func TestCreateLinkTokenIncludesWebhookWhenSet(t *testing.T) {
	fake, client, p := newPlaid(t, map[string]string{"PLAID_WEBHOOK_URL": "https://finance.example.test/webhooks/plaid"})
	fake.Respond("sandbox.plaid.com/link/token/create", httpclienttest.JSON(map[string]any{"link_token": "link-sandbox-abc"}))

	if _, err := p.CreateLinkToken(client.Context(), plaid.LinkTokenRequest{UserID: testUserID}); err != nil {
		t.Fatal(err)
	}

	fake.AssertSent(func(req *httpclienttest.Request) bool {
		return req.Data()["webhook"] == "https://finance.example.test/webhooks/plaid"
	})
}

func TestUpdateModeLinkTokenHasNoProducts(t *testing.T) {
	fake, client, p := newPlaid(t, nil)
	fake.Respond("sandbox.plaid.com/link/token/create", httpclienttest.JSON(map[string]any{"link_token": "link-sandbox-update"}))

	_, err := p.CreateLinkToken(client.Context(), plaid.LinkTokenRequest{UserID: testUserID, AccessToken: testAccessToken})
	if err != nil {
		t.Fatal(err)
	}

	fake.AssertSent(func(req *httpclienttest.Request) bool {
		data := req.Data()
		_, products := data["products"]
		_, transactions := data["transactions"]
		user, _ := data["user"].(map[string]any)

		return data["access_token"] == testAccessToken && !products && !transactions &&
			user["client_user_id"] == testUserID
	})
}

func TestProductionUsesProductionHostAndSecret(t *testing.T) {
	fake, client, p := newPlaid(t, map[string]string{"PLAID_ENV": "production"})
	fake.Respond("production.plaid.com/item/remove", httpclienttest.JSON(map[string]any{"request_id": "req-1"}))

	if p.Env() != "production" {
		t.Errorf("Env() = %q, want production", p.Env())
	}
	if err := p.RemoveItem(client.Context(), testAccessToken); err != nil {
		t.Fatal(err)
	}

	fake.AssertSent(func(req *httpclienttest.Request) bool {
		return req.URL == "https://production.plaid.com/item/remove" &&
			req.HasHeader("PLAID-CLIENT-ID", testPlaidClientID) &&
			req.HasHeader("PLAID-SECRET", testPlaidProductionSecret) &&
			req.Data()["access_token"] == testAccessToken
	})
}

func TestEmptyPlaidEnvUsesSandbox(t *testing.T) {
	fake, client, p := newPlaid(t, map[string]string{"PLAID_ENV": ""})
	fake.Respond("sandbox.plaid.com/item/remove", httpclienttest.JSON(map[string]any{"request_id": "req-1"}))

	if p.Env() != "sandbox" {
		t.Errorf("Env() = %q, want sandbox", p.Env())
	}
	if err := p.RemoveItem(client.Context(), testAccessToken); err != nil {
		t.Fatal(err)
	}

	fake.AssertSent(func(req *httpclienttest.Request) bool {
		return req.URL == "https://sandbox.plaid.com/item/remove" && req.HasHeader("PLAID-SECRET", testPlaidSandboxSecret)
	})
}

func TestUnknownPlaidEnvIsNotConfigured(t *testing.T) {
	fake, client, p := newPlaid(t, map[string]string{"PLAID_ENV": "staging"})

	err := p.RemoveItem(client.Context(), testAccessToken)
	if !errors.Is(err, plaid.ErrNotConfigured) {
		t.Fatalf("err = %v, want ErrNotConfigured", err)
	}
	if !strings.Contains(err.Error(), "PLAID_ENV") {
		t.Errorf("err = %q, want it to name PLAID_ENV", err)
	}
	fake.AssertNothingSent()
}

func TestDecodesPlaidError(t *testing.T) {
	fake, client, p := newPlaid(t, nil)
	fake.Respond("sandbox.plaid.com/item/get", httpclienttest.JSON(map[string]any{
		"error_type":      "ITEM_ERROR",
		"error_code":      "ITEM_LOGIN_REQUIRED",
		"error_message":   "the login details of this item have changed (credentials, MFA, or required user action) and a user login is required to update this information.",
		"display_message": "Please reconnect your bank.",
		"request_id":      "req-err-1",
	}).WithStatus(400))

	_, err := p.GetItem(client.Context(), testAccessToken)
	if !plaid.IsCode(err, "ITEM_LOGIN_REQUIRED") {
		t.Fatalf("err = %v, want ITEM_LOGIN_REQUIRED", err)
	}
	if plaid.IsCode(err, "ITEM_NOT_FOUND") {
		t.Error("IsCode matched the wrong code")
	}

	plaidErr, ok := errors.AsType[*plaid.Error](err)
	if !ok {
		t.Fatalf("err = %T, want *plaid.Error", err)
	}
	if plaidErr.Status != 400 || plaidErr.Type != "ITEM_ERROR" || plaidErr.RequestID != "req-err-1" ||
		plaidErr.DisplayMessage != "Please reconnect your bank." {
		t.Errorf("decoded error = %+v", plaidErr)
	}
	if strings.Contains(err.Error(), testAccessToken) || strings.Contains(err.Error(), "access-sandbox") {
		t.Errorf("error message leaks the access token: %q", err)
	}
	for _, want := range []string{"ITEM_ERROR", "ITEM_LOGIN_REQUIRED", "req-err-1"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error message %q is missing %q", err, want)
		}
	}

	// A Plaid 4xx is never retried.
	fake.AssertSentCount(1)
}

func TestRetriesServerErrors(t *testing.T) {
	fake, client, p := newPlaid(t, nil)
	fake.Respond("sandbox.plaid.com/item/remove", httpclienttest.NewSequence(
		httpclienttest.JSON(map[string]any{
			"error_type": "API_ERROR", "error_code": "INTERNAL_SERVER_ERROR", "error_message": "an unexpected error occurred", "request_id": "req-1",
		}).WithStatus(500),
		httpclienttest.JSON(map[string]any{"request_id": "req-2"}),
	))

	if err := p.RemoveItem(client.Context(), testAccessToken); err != nil {
		t.Fatal(err)
	}
	fake.AssertSentCount(2)
}

func TestRetriesConnectionErrorsThenGivesUp(t *testing.T) {
	fake, client, p := newPlaid(t, nil)
	fake.Respond("sandbox.plaid.com/*", httpclienttest.FailedConnection())

	err := p.RemoveItem(client.Context(), testAccessToken)
	if err == nil {
		t.Fatal("want an error")
	}
	if strings.Contains(err.Error(), testAccessToken) {
		t.Errorf("error message leaks the access token: %q", err)
	}
	fake.AssertSentCount(2)
}

func TestNotConfigured(t *testing.T) {
	fake, client, p := newPlaid(t, map[string]string{"PLAID_CLIENT_ID": ""})

	_, err := p.CreateLinkToken(client.Context(), plaid.LinkTokenRequest{UserID: testUserID})
	if !errors.Is(err, plaid.ErrNotConfigured) {
		t.Fatalf("err = %v, want ErrNotConfigured", err)
	}
	fake.AssertNothingSent()
}

func TestProductionWithoutProductionSecretIsNotConfigured(t *testing.T) {
	fake, client, p := newPlaid(t, map[string]string{"PLAID_ENV": "production", "PLAID_PRODUCTION_SECRET": ""})

	if _, err := p.GetAccounts(client.Context(), testAccessToken); !errors.Is(err, plaid.ErrNotConfigured) {
		t.Fatalf("err = %v, want ErrNotConfigured", err)
	}
	fake.AssertNothingSent()
}

func TestExchangePublicToken(t *testing.T) {
	fake, client, p := newPlaid(t, nil)
	fake.Respond("sandbox.plaid.com/item/public_token/exchange", httpclienttest.JSON(map[string]any{
		"access_token": testAccessToken, "item_id": "item-1", "request_id": "req-1",
	}))

	exchange, err := p.ExchangePublicToken(client.Context(), "public-sandbox-abc")
	if err != nil {
		t.Fatal(err)
	}
	if exchange.AccessToken != testAccessToken || exchange.ItemID != "item-1" {
		t.Errorf("exchange = %+v", exchange)
	}
	fake.AssertSent(func(req *httpclienttest.Request) bool {
		return req.Data()["public_token"] == "public-sandbox-abc"
	})
}

func TestGetItem(t *testing.T) {
	fake, client, p := newPlaid(t, nil)
	fake.Respond("sandbox.plaid.com/item/get", httpclienttest.Text(`{
		"item": {
			"item_id": "item-1",
			"institution_id": "ins_109508",
			"institution_name": "First Platypus Bank",
			"webhook": "",
			"error": {"error_type": "ITEM_ERROR", "error_code": "ITEM_LOGIN_REQUIRED", "error_message": "login required", "request_id": "req-item"},
			"available_products": ["balance"],
			"billed_products": ["transactions"]
		},
		"status": {"transactions": {"last_successful_update": "2026-12-01T10:00:00Z"}},
		"request_id": "req-1"
	}`))

	item, err := p.GetItem(client.Context(), testAccessToken)
	if err != nil {
		t.Fatal(err)
	}
	if item.ItemID != "item-1" || item.InstitutionID != "ins_109508" || item.InstitutionName != "First Platypus Bank" {
		t.Errorf("item = %+v", item)
	}
	if item.Error == nil || item.Error.Code != "ITEM_LOGIN_REQUIRED" {
		t.Errorf("item error = %+v", item.Error)
	}
	fake.AssertSent(func(req *httpclienttest.Request) bool { return req.Data()["access_token"] == testAccessToken })
}

func TestGetAccountsDecodesNullableBalances(t *testing.T) {
	fake, client, p := newPlaid(t, nil)
	fake.Respond("sandbox.plaid.com/accounts/get", httpclienttest.Text(`{
		"accounts": [
			{
				"account_id": "acc-checking",
				"balances": {"available": 100.1, "current": 110.25, "limit": null, "iso_currency_code": "USD", "unofficial_currency_code": null},
				"mask": "0000", "name": "Plaid Checking", "official_name": "Plaid Gold Standard 0% Interest Checking",
				"type": "depository", "subtype": "checking"
			},
			{
				"account_id": "acc-credit",
				"balances": {"available": null, "current": 410, "limit": 2000, "iso_currency_code": "USD"},
				"mask": "3333", "name": "Plaid Credit Card", "official_name": null,
				"type": "credit", "subtype": "credit card"
			}
		],
		"item": {"item_id": "item-1"},
		"request_id": "req-1"
	}`))

	accounts, err := p.GetAccounts(client.Context(), testAccessToken)
	if err != nil {
		t.Fatal(err)
	}
	if len(accounts) != 2 {
		t.Fatalf("got %d accounts", len(accounts))
	}

	checking := accounts[0]
	if checking.AccountID != "acc-checking" || checking.Name != "Plaid Checking" ||
		checking.OfficialName != "Plaid Gold Standard 0% Interest Checking" || checking.Mask != "0000" ||
		checking.Type != "depository" || checking.Subtype != "checking" || checking.ISOCurrencyCode != "USD" {
		t.Errorf("checking = %+v", checking)
	}
	assertDecimal(t, "checking current", checking.Current, "110.25")
	assertDecimal(t, "checking available", checking.Available, "100.1")
	if checking.Limit != nil {
		t.Errorf("checking limit = %v, want nil", checking.Limit)
	}

	credit := accounts[1]
	if credit.Available != nil {
		t.Errorf("credit available = %v, want nil", credit.Available)
	}
	assertDecimal(t, "credit current", credit.Current, "410")
	assertDecimal(t, "credit limit", credit.Limit, "2000")
}

func TestSyncTransactionsDecodesPage(t *testing.T) {
	fake, client, p := newPlaid(t, nil)
	fake.Respond("sandbox.plaid.com/transactions/sync", httpclienttest.Text(`{
		"added": [
			{
				"transaction_id": "tx-added", "account_id": "acc-checking", "pending_transaction_id": "tx-pending",
				"amount": 12.5, "iso_currency_code": "USD", "unofficial_currency_code": null,
				"date": "2026-11-30", "authorized_date": "2026-11-29",
				"name": "UNITED AIRLINES 0123", "merchant_name": "United Airlines", "pending": false,
				"personal_finance_category": {"primary": "TRAVEL", "detailed": "TRAVEL_FLIGHTS", "confidence_level": "VERY_HIGH"},
				"payment_channel": "in store"
			}
		],
		"modified": [
			{
				"transaction_id": "tx-modified", "account_id": "acc-checking", "pending_transaction_id": null,
				"amount": -500, "iso_currency_code": "USD",
				"date": "2026-11-28", "authorized_date": null,
				"name": "PAYROLL", "merchant_name": null, "pending": true,
				"personal_finance_category": {"primary": "INCOME", "detailed": "INCOME_WAGES", "confidence_level": "HIGH"}
			}
		],
		"removed": [{"transaction_id": "tx-removed", "account_id": "acc-checking"}],
		"accounts": [
			{"account_id": "acc-checking", "balances": {"available": 100, "current": 110, "limit": null, "iso_currency_code": "USD"},
			 "mask": "0000", "name": "Plaid Checking", "official_name": null, "type": "depository", "subtype": "checking"}
		],
		"next_cursor": "cursor-2",
		"has_more": true,
		"transactions_update_status": "HISTORICAL_UPDATE_COMPLETE",
		"request_id": "req-1"
	}`))

	page, err := p.SyncTransactions(client.Context(), testAccessToken, "")
	if err != nil {
		t.Fatal(err)
	}

	if len(page.Added) != 1 || len(page.Modified) != 1 || len(page.Removed) != 1 || len(page.Accounts) != 1 {
		t.Fatalf("page = %+v", page)
	}
	if page.NextCursor != "cursor-2" || !page.HasMore || page.UpdateStatus != "HISTORICAL_UPDATE_COMPLETE" {
		t.Errorf("page metadata = %q %v %q", page.NextCursor, page.HasMore, page.UpdateStatus)
	}

	added := page.Added[0]
	if added.TransactionID != "tx-added" || added.AccountID != "acc-checking" || added.PendingTransactionID != "tx-pending" ||
		added.Name != "UNITED AIRLINES 0123" || added.MerchantName != "United Airlines" || added.ISOCurrencyCode != "USD" ||
		added.Date != "2026-11-30" || added.AuthorizedDate != "2026-11-29" || added.Pending {
		t.Errorf("added = %+v", added)
	}
	if added.Amount.String() != "12.5" {
		t.Errorf("added amount = %s", added.Amount)
	}
	if added.Category != (plaid.PFC{Primary: "TRAVEL", Detailed: "TRAVEL_FLIGHTS", ConfidenceLevel: "VERY_HIGH"}) {
		t.Errorf("added category = %+v", added.Category)
	}
	if !strings.Contains(string(added.Raw), `"payment_channel": "in store"`) {
		t.Errorf("added raw = %s, want the transaction's own JSON", added.Raw)
	}

	modified := page.Modified[0]
	if modified.TransactionID != "tx-modified" || modified.PendingTransactionID != "" || modified.MerchantName != "" ||
		modified.AuthorizedDate != "" || !modified.Pending || modified.Amount.String() != "-500" {
		t.Errorf("modified = %+v", modified)
	}
	if strings.Contains(string(modified.Raw), "tx-added") {
		t.Errorf("modified raw holds another transaction: %s", modified.Raw)
	}

	if page.Removed[0] != (plaid.RemovedTransaction{TransactionID: "tx-removed", AccountID: "acc-checking"}) {
		t.Errorf("removed = %+v", page.Removed[0])
	}
	if page.Accounts[0].AccountID != "acc-checking" {
		t.Errorf("accounts = %+v", page.Accounts)
	}

	fake.AssertSent(func(req *httpclienttest.Request) bool {
		data := req.Data()
		_, cursor := data["cursor"]

		return data["count"] == float64(500) && data["access_token"] == testAccessToken && !cursor
	})
}

func TestSyncTransactionsSendsCursor(t *testing.T) {
	fake, client, p := newPlaid(t, nil)
	fake.Respond("sandbox.plaid.com/transactions/sync", httpclienttest.JSON(map[string]any{
		"added": []any{}, "modified": []any{}, "removed": []any{}, "accounts": []any{},
		"next_cursor": "cursor-3", "has_more": false, "transactions_update_status": "NOT_READY",
	}))

	page, err := p.SyncTransactions(client.Context(), testAccessToken, "cursor-2")
	if err != nil {
		t.Fatal(err)
	}
	if page.NextCursor != "cursor-3" || page.HasMore {
		t.Errorf("page = %+v", page)
	}
	fake.AssertSent(func(req *httpclienttest.Request) bool { return req.Data()["cursor"] == "cursor-2" })
}

func TestDecodesAmountsExactly(t *testing.T) {
	fake, client, p := newPlaid(t, nil)
	fake.Respond("sandbox.plaid.com/transactions/sync", httpclienttest.Text(`{
		"added": [
			{"transaction_id": "tx-1", "account_id": "acc-1", "amount": 1234.56, "date": "2026-11-01", "name": "A", "pending": false},
			{"transaction_id": "tx-2", "account_id": "acc-1", "amount": 0.1, "date": "2026-11-02", "name": "B", "pending": false},
			{"transaction_id": "tx-3", "account_id": "acc-1", "amount": -25, "date": "2026-11-03", "name": "C", "pending": false},
			{"transaction_id": "tx-4", "account_id": "acc-1", "amount": 90071992547409.93, "date": "2026-11-04", "name": "D", "pending": false}
		],
		"modified": [], "removed": [], "accounts": [],
		"next_cursor": "c", "has_more": false, "transactions_update_status": "HISTORICAL_UPDATE_COMPLETE"
	}`))

	page, err := p.SyncTransactions(client.Context(), testAccessToken, "")
	if err != nil {
		t.Fatal(err)
	}

	// The last amount has more significant digits than a float64 holds.
	want := []string{"1234.56", "0.1", "-25", "90071992547409.93"}
	if len(page.Added) != len(want) {
		t.Fatalf("got %d transactions", len(page.Added))
	}
	for i, tx := range page.Added {
		if tx.Amount.String() != want[i] {
			t.Errorf("%s amount = %s, want %s", tx.TransactionID, tx.Amount, want[i])
		}
	}
}

func TestWebhookVerificationKey(t *testing.T) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	point, err := key.PublicKey.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	x := base64.RawURLEncoding.EncodeToString(point[1:33])
	y := base64.RawURLEncoding.EncodeToString(point[33:])

	fake, client, p := newPlaid(t, nil)
	fake.Respond("sandbox.plaid.com/webhook_verification_key/get", httpclienttest.JSON(map[string]any{
		"key": map[string]any{
			"alg": "ES256", "created_at": 1560466150, "crv": "P-256", "expired_at": nil,
			"kid": "kid-1", "kty": "EC", "use": "sig", "x": x, "y": y,
		},
		"request_id": "req-1",
	}))

	got, expiredAt, err := p.WebhookVerificationKey(client.Context(), "kid-1")
	if err != nil {
		t.Fatal(err)
	}
	if !got.Equal(&key.PublicKey) {
		t.Error("decoded key differs from the generated key")
	}
	if expiredAt != 0 {
		t.Errorf("expired_at = %d, want 0", expiredAt)
	}
	fake.AssertSent(func(req *httpclienttest.Request) bool { return req.Data()["key_id"] == "kid-1" })
}

func TestWebhookVerificationKeyExpiredAt(t *testing.T) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	point, _ := key.PublicKey.Bytes()

	fake, client, p := newPlaid(t, nil)
	fake.Respond("sandbox.plaid.com/webhook_verification_key/get", httpclienttest.JSON(map[string]any{
		"key": map[string]any{
			"alg": "ES256", "crv": "P-256", "expired_at": 1765000000, "kid": "kid-old", "kty": "EC", "use": "sig",
			"x": base64.RawURLEncoding.EncodeToString(point[1:33]), "y": base64.RawURLEncoding.EncodeToString(point[33:]),
		},
	}))

	_, expiredAt, err := p.WebhookVerificationKey(client.Context(), "kid-old")
	if err != nil {
		t.Fatal(err)
	}
	if expiredAt != 1765000000 {
		t.Errorf("expired_at = %d", expiredAt)
	}
}

func TestWebhookVerificationKeyRejectsBadKeys(t *testing.T) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	point, _ := key.PublicKey.Bytes()
	x := base64.RawURLEncoding.EncodeToString(point[1:33])
	y := base64.RawURLEncoding.EncodeToString(point[33:])
	offCurve := make([]byte, 32)
	copy(offCurve, point[33:])
	offCurve[31] ^= 1

	cases := map[string]map[string]any{
		"other curve":     {"alg": "ES256", "crv": "P-384", "kty": "EC", "x": x, "y": y},
		"other algorithm": {"alg": "RS256", "crv": "P-256", "kty": "EC", "x": x, "y": y},
		"off curve":       {"alg": "ES256", "crv": "P-256", "kty": "EC", "x": x, "y": base64.RawURLEncoding.EncodeToString(offCurve)},
		"bad encoding":    {"alg": "ES256", "crv": "P-256", "kty": "EC", "x": "!!", "y": y},
	}
	for name, jwk := range cases {
		t.Run(name, func(t *testing.T) {
			fake, client, p := newPlaid(t, nil)
			fake.Respond("sandbox.plaid.com/webhook_verification_key/get", httpclienttest.JSON(map[string]any{"key": jwk}))

			if _, _, err := p.WebhookVerificationKey(client.Context(), "kid-1"); err == nil {
				t.Error("want an error")
			}
		})
	}
}

func assertDecimal(t *testing.T, name string, got interface{ String() string }, want string) {
	t.Helper()

	if got == nil || got.String() != want {
		t.Errorf("%s = %v, want %s", name, got, want)
	}
}

func TestSandboxResetLogin(t *testing.T) {
	fake, client, p := newPlaid(t, nil)
	fake.Respond("sandbox.plaid.com/sandbox/item/reset_login", httpclienttest.JSON(map[string]any{"reset_login": true, "request_id": "r"}))

	if err := p.SandboxResetLogin(client.Context(), testAccessToken); err != nil {
		t.Fatal(err)
	}

	fake.AssertSentCount(1)
	fake.AssertSent(func(req *httpclienttest.Request) bool {
		return req.URL == "https://sandbox.plaid.com/sandbox/item/reset_login" && req.Data()["access_token"] == testAccessToken
	})
}

func TestSandboxResetLoginRefusesOutsideSandbox(t *testing.T) {
	fake, client, p := newPlaid(t, map[string]string{"PLAID_ENV": "production"})

	if err := p.SandboxResetLogin(client.Context(), testAccessToken); !errors.Is(err, plaid.ErrNotSandbox) {
		t.Errorf("err = %v, want ErrNotSandbox", err)
	}

	fake.AssertNothingSent()
}
