package models

import (
	"time"
	"uuid"

	"go.laravel.com/crypt"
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
	LastSyncedAt    *time.Time              `json:"last_synced_at"`
	CreatedAt       time.Time               `json:"created_at"`
	UpdatedAt       time.Time               `json:"updated_at"`

	UserGroup *UserGroup `json:"user_group,omitzero" model:"belongs_to"`
	User      *User      `json:"user,omitzero" model:"belongs_to"`
}
