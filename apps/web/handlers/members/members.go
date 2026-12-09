// Package members shows the people in the current user group and its
// pending invitations.
package members

import (
	"time"
	"uuid"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/models"
)

type member struct {
	ID    uuid.UUID `json:"id"`
	Name  string    `json:"name"`
	Email string    `json:"email"`
	Role  string    `json:"role"`
}

type pendingInvitation struct {
	ID        uuid.UUID `json:"id"`
	Email     string    `json:"email"`
	ExpiresAt time.Time `json:"expires_at"`
}

// Index lists the group's members, owners first, and its pending invitations.
func Index(r *web.Request) *web.Response {
	groupID, err := models.CurrentGroupID(r)
	if err != nil {
		return web.Fail(err)
	}

	members, err := db.Table("user_group_members as m").
		Join("users as u", "u.id", "=", "m.user_id").
		WhereEq("m.user_group_id", groupID).
		Select("u.id", "u.name", "u.email", "m.role").
		OrderByRaw("case when m.role = ? then 0 else 1 end", models.RoleOwner).
		OrderBy("m.created_at").
		Get[member](r)
	if err != nil {
		return web.Fail(err)
	}

	invitations, err := models.PendingInvitations().
		Where("user_group_id", "=", groupID).
		OrderBy("created_at").
		Get(r)
	if err != nil {
		return web.Fail(err)
	}

	pending := make([]pendingInvitation, 0, len(invitations))
	for _, invitation := range invitations {
		pending = append(pending, pendingInvitation{ID: invitation.ID, Email: invitation.Email, ExpiresAt: invitation.ExpiresAt})
	}

	canInvite, err := auth.Can(r, models.CreateInvitation(groupID))
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Members/Index", inertia.Props{
		"members":     members,
		"invitations": pending,
		"can":         map[string]bool{"invite": canInvite},
	})
}
