// Package accounts shows the current group's bank connections and their
// accounts.
package accounts

import (
	"slices"
	"time"
	"uuid"

	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/numeric"
	"go.laravel.com/web"

	"app/banksync"
	"app/models"
	"app/services"
)

type item struct {
	ID              uuid.UUID  `json:"id"`
	InstitutionID   string     `json:"institution_id"`
	InstitutionName string     `json:"institution_name"`
	Environment     string     `json:"environment"`
	Status          string     `json:"status"`
	UpdateStatus    string     `json:"update_status"`
	LastError       *string    `json:"last_error"`
	Warning         *string    `json:"warning"`
	LastSyncedAt    *time.Time `json:"last_synced_at"`
	Accounts        []account  `json:"accounts"`
}

// account carries balances as strings with two decimals, since the database
// may drop trailing zeros (110.50 comes back as 110.5).
type account struct {
	ID               uuid.UUID `json:"id"`
	Name             string    `json:"name"`
	OfficialName     string    `json:"official_name"`
	Mask             string    `json:"mask"`
	Type             string    `json:"type"`
	Subtype          string    `json:"subtype"`
	CurrentBalance   *string   `json:"current_balance"`
	AvailableBalance *string   `json:"available_balance"`
	ISOCurrencyCode  string    `json:"iso_currency_code"`
	Hidden           bool      `json:"hidden"`
}

// Index lists the group's Plaid items, newest first, with their accounts.
// Items of the other Plaid environment are listed too; the page shows them
// read-only. The Trial slot count covers every group, but only the number is
// shown.
func Index(r *web.Request) *web.Response {
	groupID, err := models.CurrentGroupID(r)
	if err != nil {
		return web.Fail(err)
	}

	plaidItems, err := model.Query[models.PlaidItem]().
		WhereEq("user_group_id", groupID).
		OrderByDesc("created_at").
		Get(r)
	if err != nil {
		return web.Fail(err)
	}

	plaidAccounts, err := model.Query[models.Account]().
		WhereEq("user_group_id", groupID).
		WhereNotNull("plaid_item_id").
		OrderBy("name").
		Get(r)
	if err != nil {
		return web.Fail(err)
	}

	used, err := banksync.SlotsUsed(r)
	if err != nil {
		return web.Fail(err)
	}

	env := services.From(r).Plaid.Env()

	return inertia.Render("Accounts/Index", inertia.Props{
		"items":               items(plaidItems, plaidAccounts),
		"linked_institutions": linkedInstitutions(plaidItems, env),
		"plaid_env":           env,
		"slots":               map[string]int{"used": used, "limit": banksync.TrialLimit},
	})
}

func items(plaidItems []models.PlaidItem, plaidAccounts []models.Account) []item {
	byItem := map[uuid.UUID][]account{}
	for _, a := range plaidAccounts {
		byItem[*a.PlaidItemID] = append(byItem[*a.PlaidItemID], account{
			ID:               a.ID,
			Name:             a.Name,
			OfficialName:     a.OfficialName,
			Mask:             a.Mask,
			Type:             a.Type,
			Subtype:          a.Subtype,
			CurrentBalance:   money(a.CurrentBalance),
			AvailableBalance: money(a.AvailableBalance),
			ISOCurrencyCode:  a.ISOCurrencyCode,
			Hidden:           a.Hidden,
		})
	}

	list := make([]item, 0, len(plaidItems))
	for _, i := range plaidItems {
		list = append(list, item{
			ID:              i.ID,
			InstitutionID:   i.InstitutionID,
			InstitutionName: i.InstitutionName,
			Environment:     i.Environment,
			Status:          i.Status,
			UpdateStatus:    i.UpdateStatus,
			LastError:       i.LastError,
			Warning:         i.Warning,
			LastSyncedAt:    i.LastSyncedAt,
			Accounts:        append([]account{}, byItem[i.ID]...),
		})
	}

	return list
}

// institution is a bank the group already has a live connection to.
type institution struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// linkedInstitutions lists the banks the group already has a live connection
// to in the Plaid environment env, once each, so the page can warn before a
// duplicate uses a Trial slot.
func linkedInstitutions(plaidItems []models.PlaidItem, env string) []institution {
	list := []institution{}
	for _, i := range plaidItems {
		live := i.Status != models.ItemRemoved && i.Environment == env
		seen := slices.ContainsFunc(list, func(linked institution) bool { return linked.ID == i.InstitutionID })
		if live && i.InstitutionID != "" && !seen {
			list = append(list, institution{ID: i.InstitutionID, Name: i.InstitutionName})
		}
	}

	return list
}

func money(amount *numeric.Decimal) *string {
	if amount == nil {
		return nil
	}

	return new(amount.Round(2).String())
}
