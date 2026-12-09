package banksync

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"uuid"

	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/httpclient"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/models"
	"app/plaid"
	"app/services"
)

// ErrItemInOtherGroup means the Plaid item being linked already belongs to
// another user group, which keeps it.
var ErrItemInOtherGroup = errors.New("banksync: the Plaid item belongs to another user group")

// OtherEnvironmentError means an item was linked in another Plaid
// environment than PLAID_ENV. Its access token only works on that
// environment's host, so the app leaves the item alone: Plaid answers a
// token from the wrong environment with INVALID_ACCESS_TOKEN, which Remove
// would otherwise take for "already removed".
type OtherEnvironmentError struct {
	Environment string
}

func (e *OtherEnvironmentError) Error() string {
	return fmt.Sprintf("banksync: the Plaid item belongs to the %s environment", e.Environment)
}

// CheckEnvironment returns an *OtherEnvironmentError unless item belongs to
// the Plaid environment the app runs against, or ErrNotConfigured when
// PLAID_ENV is invalid.
func CheckEnvironment(ctx context.Context, item *models.PlaidItem) error {
	env := services.From(ctx).Plaid.Env()
	if env == "" {
		return plaid.ErrNotConfigured
	}
	if item.Environment != env {
		return &OtherEnvironmentError{Environment: item.Environment}
	}

	return nil
}

// Institution is the bank Plaid Link reported for a new item. Link may leave
// it empty; Link fills it in from Plaid when it can.
type Institution struct {
	ID   string
	Name string
}

// Link exchanges Link's public token and saves the item in the group of
// user, with its access token encrypted. Linking an item_id the group already
// has updates that item instead of adding a second one.
//
// Once the token is exchanged the item exists at Plaid (and uses a Trial slot
// in production), so it's saved before the item's details and accounts are
// fetched. If those calls fail, the item is kept and the first sync fills
// them in.
func Link(ctx context.Context, user *models.User, groupID uuid.UUID, publicToken string, institution Institution) (models.PlaidItem, error) {
	client := services.From(ctx).Plaid
	if client.Env() == "" {
		return models.PlaidItem{}, plaid.ErrNotConfigured
	}

	if institution.Name == "" {
		institution.Name = "Unknown bank"
	}

	exchange, err := client.ExchangePublicToken(ctx, publicToken)
	if err != nil {
		return models.PlaidItem{}, err
	}

	item, err := saveItem(ctx, models.PlaidItem{
		UserGroupID:     groupID,
		UserID:          user.ID,
		Environment:     client.Env(),
		ItemID:          exchange.ItemID,
		AccessToken:     crypt.NewEncrypted(exchange.AccessToken),
		InstitutionID:   institution.ID,
		InstitutionName: institution.Name,
		Status:          models.ItemActive,
	})
	if err != nil {
		return models.PlaidItem{}, err
	}

	if err := refresh(ctx, &item); err != nil {
		slog.WarnContext(ctx, "loading a new Plaid item's details failed; the first sync loads them", "plaid_item_id", item.ID, "error", err)
	}

	return item, nil
}

// saveItem upserts item on its Plaid item_id. When the item_id belongs to
// another group, the scoped read finds nothing and the transaction rolls the
// upsert back, so the other group's item is never moved or overwritten.
// Linking again clears the item's error and webhook warning.
func saveItem(ctx context.Context, item models.PlaidItem) (models.PlaidItem, error) {
	var saved models.PlaidItem
	err := db.Transaction(ctx, func(ctx context.Context) error {
		_, err := model.Upsert(ctx, []models.PlaidItem{item}, []string{"item_id"},
			"access_token", "institution_id", "institution_name", "status", "last_error", "warning", "warning_at")
		if err != nil {
			return err
		}

		saved, err = model.Query[models.PlaidItem]().
			WhereEq("item_id", item.ItemID).
			WhereEq("user_group_id", item.UserGroupID).
			First(ctx)
		if db.IsNotFound(err) {
			return ErrItemInOtherGroup
		}

		return err
	})

	return saved, err
}

// refresh updates the item's institution from Plaid and saves its accounts.
func refresh(ctx context.Context, item *models.PlaidItem) error {
	client := services.From(ctx).Plaid

	details, err := client.GetItem(ctx, item.AccessToken.Value)
	if err != nil {
		return err
	}
	if details.InstitutionID != "" && details.InstitutionName != "" {
		err := model.Update(ctx, item, db.Values{
			"institution_id":   details.InstitutionID,
			"institution_name": details.InstitutionName,
		})
		if err != nil {
			return err
		}
	}

	accounts, err := client.GetAccounts(ctx, item.AccessToken.Value)
	if err != nil {
		return err
	}

	return SaveAccounts(ctx, item, accounts)
}

// SaveAccounts upserts the item's accounts on their Plaid account_id. New
// accounts belong to the item's group and to the user who linked it; an
// existing account keeps its owner and its hidden flag. An account_id that
// belongs to another item is skipped, so an account never changes item or
// group.
func SaveAccounts(ctx context.Context, item *models.PlaidItem, accounts []plaid.Account) error {
	ids := make([]string, 0, len(accounts))
	for _, account := range accounts {
		ids = append(ids, account.AccountID)
	}
	existing, err := model.Query[models.Account]().WhereIn("plaid_account_id", ids).Get(ctx)
	if err != nil {
		return err
	}
	taken := map[string]bool{}
	for _, account := range existing {
		if account.PlaidItemID == nil || *account.PlaidItemID != item.ID {
			slog.WarnContext(ctx, "skipping a Plaid account that belongs to another item", "plaid_item_id", item.ID, "plaid_account_id", *account.PlaidAccountID)
			taken[*account.PlaidAccountID] = true
		}
	}

	rows := make([]models.Account, 0, len(accounts))
	for _, account := range accounts {
		if taken[account.AccountID] {
			continue
		}
		rows = append(rows, models.Account{
			UserGroupID:      item.UserGroupID,
			UserID:           item.UserID,
			Source:           models.SourcePlaid,
			PlaidItemID:      &item.ID,
			PlaidAccountID:   new(account.AccountID),
			Name:             account.Name,
			OfficialName:     account.OfficialName,
			Mask:             account.Mask,
			Type:             account.Type,
			Subtype:          account.Subtype,
			CurrentBalance:   account.Current,
			AvailableBalance: account.Available,
			CreditLimit:      account.Limit,
			ISOCurrencyCode:  account.ISOCurrencyCode,
		})
	}

	_, err = model.Upsert(ctx, rows, []string{"plaid_account_id"},
		"name", "official_name", "mask", "type", "subtype",
		"current_balance", "available_balance", "credit_limit", "iso_currency_code")

	return err
}

// Remove asks Plaid to invalidate the item's access token and marks the item
// removed. The row stays: its accounts and transactions keep pointing at it,
// and it still counts as a used Trial slot.
func Remove(ctx context.Context, item *models.PlaidItem) error {
	if item.Status == models.ItemRemoved {
		return nil
	}
	if err := CheckEnvironment(ctx, item); err != nil {
		return err
	}

	// A retried call whose first attempt went through finds the item already
	// gone...
	err := services.From(ctx).Plaid.RemoveItem(ctx, item.AccessToken.Value)
	if err != nil && !plaid.IsCode(err, "ITEM_NOT_FOUND") && !plaid.IsCode(err, "INVALID_ACCESS_TOKEN") {
		return err
	}

	return model.Update(ctx, item, db.Values{"status": models.ItemRemoved})
}

// Message explains err in words that are safe to show the user: no tokens,
// no request details.
func Message(err error) string {
	if errors.Is(err, plaid.ErrNotConfigured) {
		return "Plaid is not configured: check PLAID_ENV, PLAID_CLIENT_ID and the matching secret in .env."
	}
	if errors.Is(err, ErrItemInOtherGroup) {
		return "This bank connection can't be added."
	}
	if other, ok := errors.AsType[*OtherEnvironmentError](err); ok {
		return "This connection belongs to " + environmentName(other.Environment) + ". Switch PLAID_ENV to manage it."
	}

	if _, ok := errors.AsType[*httpclient.ConnectionError](err); ok {
		return "Plaid couldn't be reached. Try again in a minute."
	}

	plaidErr, ok := errors.AsType[*plaid.Error](err)
	switch {
	case !ok:
		return "Something went wrong. Try again in a minute."
	case plaidErr.Code == "":
		return "Plaid couldn't be reached. Try again in a minute."
	case plaidErr.Code == "INVALID_API_KEYS":
		return "Plaid rejected the API keys: check PLAID_CLIENT_ID and the secret for PLAID_ENV in .env."
	case plaidErr.DisplayMessage != "":
		return plaidErr.DisplayMessage
	default:
		return "Plaid didn't accept the request. Try again in a minute."
	}
}

// HTTPError turns a failed Plaid call into an error for web.Fail: 503 when
// Plaid isn't configured, 409 for an item of the other environment, 502
// otherwise, each carrying Message(err). The cause of a 502 is logged here,
// since the response never includes it.
func HTTPError(ctx context.Context, err error) error {
	if errors.Is(err, plaid.ErrNotConfigured) {
		return web.Errorf(http.StatusServiceUnavailable, "%s", Message(err))
	}
	if _, ok := errors.AsType[*OtherEnvironmentError](err); ok {
		return web.Errorf(http.StatusConflict, "%s", Message(err))
	}

	slog.WarnContext(ctx, "a Plaid call failed", "error", err)

	return web.Errorf(http.StatusBadGateway, "%s", Message(err))
}

func environmentName(env string) string {
	switch env {
	case plaid.Sandbox:
		return "Sandbox"
	case plaid.Production:
		return "Production"
	default:
		return "another Plaid environment"
	}
}
