package models

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"time"
	"uuid"

	"go.laravel.com/auth"
	"go.laravel.com/model"
)

// Roles a user can hold in a user group.
const (
	RoleOwner  = "owner"
	RoleMember = "member"
)

// UserGroupMember links a user to their user group. In v1 each user belongs
// to exactly one group (user_id is unique).
type UserGroupMember struct {
	ID          uuid.UUID `json:"id"`
	UserGroupID uuid.UUID `json:"user_group_id"`
	UserID      uuid.UUID `json:"user_id"`
	Role        string    `json:"role"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// ErrNoGroup reports that the logged-in user has no user group membership.
// It renders as 403 Forbidden.
var ErrNoGroup error = noGroupError{}

type noGroupError struct{}

func (noGroupError) Error() string   { return "models: the current user doesn't belong to a user group" }
func (noGroupError) StatusCode() int { return http.StatusForbidden }

// CurrentGroupID returns the ID of the logged-in user's user group. It
// returns auth.ErrUnauthenticated for a guest and ErrNoGroup when the user
// has no membership, so handlers can pass either straight to web.Fail.
func CurrentGroupID(ctx context.Context) (uuid.UUID, error) {
	user := CurrentUser(ctx)
	if user == nil {
		return uuid.UUID{}, auth.ErrUnauthenticated
	}

	member, err := model.Query[UserGroupMember]().Where("user_id", "=", user.ID).First(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return uuid.UUID{}, ErrNoGroup
	}
	if err != nil {
		return uuid.UUID{}, err
	}

	return member.UserGroupID, nil
}
