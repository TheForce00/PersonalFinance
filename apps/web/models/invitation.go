package models

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"time"
	"uuid"

	"go.laravel.com/auth"
	"go.laravel.com/model"
)

// InvitationLifetime is how long an invitation link stays valid.
const InvitationLifetime = 7 * 24 * time.Hour

// Invitation lets someone create an account in the inviter's user group. Only
// the SHA-256 of its token is stored, so the link is shown once, when the
// invitation is created.
type Invitation struct {
	ID          uuid.UUID  `json:"id"`
	UserGroupID uuid.UUID  `json:"user_group_id"`
	InvitedByID uuid.UUID  `json:"invited_by_id"`
	Email       string     `json:"email"`
	TokenHash   string     `json:"-"`
	ExpiresAt   time.Time  `json:"expires_at"`
	AcceptedAt  *time.Time `json:"accepted_at"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

// NewInvitationToken returns a random 256-bit token, base64url-encoded
// without padding, and the hash to store for it.
func NewInvitationToken() (token, hash string) {
	secret := make([]byte, 32)
	rand.Read(secret) // crypto/rand.Read never returns an error.
	token = base64.RawURLEncoding.EncodeToString(secret)

	return token, HashInvitationToken(token)
}

// HashInvitationToken returns the hex-encoded SHA-256 of token. A plain hash
// is enough here: the token is 256 random bits, so it can't be guessed.
func HashInvitationToken(token string) string {
	sum := sha256.Sum256([]byte(token))

	return hex.EncodeToString(sum[:])
}

// PendingInvitations queries the invitations that are neither accepted nor
// expired.
func PendingInvitations() *model.Builder[Invitation] {
	return model.Query[Invitation]().WhereNull("accepted_at").WhereFuture("expires_at")
}

// FindPendingInvitation returns the pending invitation whose token is token.
// Unknown, tampered, expired and accepted tokens all return a not-found
// error, so callers can't tell them apart.
func FindPendingInvitation(ctx context.Context, token string) (Invitation, error) {
	return PendingInvitations().Where("token_hash", "=", HashInvitationToken(token)).First(ctx)
}

// CreateInvitation allows the owners of a user group to invite people to it.
func CreateInvitation(groupID uuid.UUID) auth.Ability[User] {
	return func(ctx context.Context, user *User) error {
		return allowOwner(ctx, user, groupID)
	}
}

// DeleteInvitation allows the owners of the invitation's user group to revoke it.
func DeleteInvitation(invitation *Invitation) auth.Ability[User] {
	return func(ctx context.Context, user *User) error {
		return allowOwner(ctx, user, invitation.UserGroupID)
	}
}

func allowOwner(ctx context.Context, user *User, groupID uuid.UUID) error {
	owner, err := model.Query[UserGroupMember]().
		Where("user_id", "=", user.ID).
		Where("user_group_id", "=", groupID).
		Where("role", "=", RoleOwner).
		Exists(ctx)
	if err != nil {
		return err
	}

	return auth.Allow(owner)
}
