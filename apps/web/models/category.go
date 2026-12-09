package models

import (
	"time"
	"uuid"
)

// Kinds of category. Spending counts expense categories, income counts
// income categories, and transfers count as neither.
const (
	KindExpense  = "expense"
	KindIncome   = "income"
	KindTransfer = "transfer"
)

// Category is a node of a user group's category tree. PlaidDetailed maps a
// Plaid detailed category to this node wherever it is moved or renamed.
type Category struct {
	ID            uuid.UUID  `json:"id"`
	UserGroupID   uuid.UUID  `json:"user_group_id"`
	ParentID      *uuid.UUID `json:"parent_id"`
	Name          string     `json:"name"`
	Position      int64      `json:"position" db:",default"`
	PlaidDetailed *string    `json:"plaid_detailed"`
	Kind          string     `json:"kind"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
}
