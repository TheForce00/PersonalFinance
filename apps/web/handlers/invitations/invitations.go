// Package invitations lets group owners invite people and revoke invitations.
package invitations

import (
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/date"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/models"
)

// InviteForm is the "Invite someone" form on the members page. The global
// TrimStrings middleware trims the email and the tag lowercases it, so the
// checks below and the stored row see the normalized address.
type InviteForm struct {
	Email string `json:"email" transform:"lowercase"`
}

func (f *InviteForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Email,
			rule.Bail,
			rule.Required,
			rule.Email,
			rule.Max(255),
			rule.Message(model.Unique[models.User](), "Someone with this email already has an account."),
		),
	)
}

// Store creates an invitation to the current group and flashes its link,
// which is never shown again: only the token's hash is stored.
func Store(r *web.Request) *web.Response {
	groupID, err := models.CurrentGroupID(r)
	if err != nil {
		return web.Fail(err)
	}

	if err := auth.Authorize(r, models.CreateInvitation(groupID)); err != nil {
		return web.Fail(err)
	}

	form, err := r.Validate[InviteForm]()
	if err != nil {
		return web.Fail(err)
	}

	pending, err := models.PendingInvitations().
		Where("user_group_id", "=", groupID).
		Where("email", "=", form.Email).
		Exists(r)
	if err != nil {
		return web.Fail(err)
	}
	if pending {
		return web.Invalid("email", "This email already has a pending invitation. Revoke it to create a new link.")
	}

	token, hash := models.NewInvitationToken()
	invitation := models.Invitation{
		UserGroupID: groupID,
		InvitedByID: models.CurrentUser(r).ID,
		Email:       form.Email,
		TokenHash:   hash,
		ExpiresAt:   date.Now(r).Add(models.InvitationLifetime),
	}
	if err := model.Create(r, &invitation); err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "success", "Invitation created — copy the link below. It's shown only once.")
	inertia.Flash(r, "invite_url", acceptURL(r, token))

	return web.RedirectRoute("members")
}

// Destroy revokes an invitation of the current group. Invitations of other
// groups, and malformed IDs, are not found.
func Destroy(r *web.Request) *web.Response {
	groupID, err := models.CurrentGroupID(r)
	if err != nil {
		return web.Fail(err)
	}

	invitation, err := model.Query[models.Invitation]().
		Where("user_group_id", "=", groupID).
		FromRoute(r, "invitation")
	if err != nil {
		return web.Fail(err)
	}

	if err := auth.Authorize(r, models.DeleteInvitation(&invitation)); err != nil {
		return web.Fail(err)
	}

	if err := model.Delete(r, &invitation); err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "success", "Invitation revoked.")

	return web.RedirectRoute("members")
}

// acceptURL builds the link from APP_URL rather than the request's Host
// header, so a spoofed Host can't make the app hand out a link to another site.
func acceptURL(r *web.Request, token string) string {
	return config.From(r).App.URL + "/invitations/accept/" + token
}
