package models

import (
	"time"
	"uuid"

	"go.laravel.com/crypt"
	"go.laravel.com/model"
)

// Statuses of a Plaid item.
const (
	ItemActive        = "active"
	ItemLoginRequired = "login_required"
	ItemError         = "error"
	ItemRemoved       = "removed"
)

// PlaidItem is a bank login linked through Plaid. Its access token is
// encrypted at rest and never leaves the server.
type PlaidItem struct {
	ID              uuid.UUID               `json:"id"`
	UserGroupID     uuid.UUID               `json:"user_group_id"`
	UserID          uuid.UUID               `json:"user_id"`
	Environment     string                  `json:"environment"`
	ItemID          string                  `json:"item_id"`
	AccessToken     crypt.Encrypted[string] `json:"-"`
	InstitutionID   string                  `json:"institution_id"`
	InstitutionName string                  `json:"institution_name"`
	SyncCursor      *string                 `json:"-"`
	UpdateStatus    string                  `json:"update_status" db:",default"`
	Status          string                  `json:"status" db:",default"`
	LastError       *string                 `json:"last_error"`
	// Warning is an advisory Plaid webhook code, such as PENDING_EXPIRATION.
	// Syncs leave it alone; reconnecting the item clears it.
	Warning      *string    `json:"warning"`
	WarningAt    *time.Time `json:"warning_at"`
	LastSyncedAt *time.Time `json:"last_synced_at"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`

	UserGroup *UserGroup `json:"user_group,omitzero" model:"belongs_to"`
	User      *User      `json:"user,omitzero" model:"belongs_to"`
}

// PlaidItemFromRoute loads the item named by the route parameter param from
// the current user's group. Another group's item, or a malformed ID, is not
// found (404), so other groups can't learn which IDs exist.
func PlaidItemFromRoute(r model.Request, param string) (PlaidItem, error) {
	groupID, err := CurrentGroupID(r)
	if err != nil {
		return PlaidItem{}, err
	}

	return model.Query[PlaidItem]().WhereEq("user_group_id", groupID).FromRoute(r, param)
}
