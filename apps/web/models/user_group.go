package models

import (
	"time"
	"uuid"
)

// UserGroup is the tenant: every data table carries a user_group_id, and
// every query is scoped to the current user's group.
type UserGroup struct {
	ID        uuid.UUID `json:"id"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}
