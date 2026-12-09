// Package acceptances lets an invitee accept an invitation: they choose a
// name and password, and join the inviter's user group as a member.
package acceptances

import (
	"context"
	"errors"
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/models"
)

// errInvalid covers every reason an invitation link can't be used, so the
// page never reveals which one applied.
var errInvalid = errors.New("acceptances: the invitation is invalid")

// AcceptForm is the form an invitee fills in. The email comes from the
// invitation, never from the request.
type AcceptForm struct {
	Name     string `json:"name"`
	Password string `json:"password"`
}

func (f *AcceptForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
		rule.Field(&f.Password, rule.Required, rule.Password, hash.Password, rule.Confirmed),
	)
}

// Create shows the accept form for a usable invitation link.
func Create(r *web.Request) *web.Response {
	invitation, err := findUsable(r)
	if err != nil {
		return failInvalid(err)
	}

	return inertia.Render("Invitations/Accept", inertia.Props{"email": invitation.Email})
}

// Store creates the invitee's account in the invitation's group, marks the
// invitation accepted, and logs the new user in.
func Store(r *web.Request) *web.Response {
	invitation, err := findUsable(r)
	if err != nil {
		return failInvalid(err)
	}

	form, err := r.Validate[AcceptForm]()
	if err != nil {
		return web.Fail(err)
	}

	// Hash before the transaction, so bcrypt doesn't hold the write lock.
	hashed, err := hash.Make(r, form.Password)
	if err != nil {
		return web.Fail(err)
	}

	user, err := db.TransactionValue(r, func(ctx context.Context) (models.User, error) {
		return accept(ctx, invitation, form.Name, hashed)
	})
	if err != nil {
		return failInvalid(err)
	}

	if err := auth.Login(r, &user, false); err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "success", "Welcome, "+user.Name+"!")

	return web.RedirectRoute("dashboard")
}

// accept claims the invitation and creates the user and their membership.
// Claiming with "accepted_at is null" means two requests racing on one link
// can't both succeed, and the unique email index stops an account created
// since the check in findUsable from being taken over.
func accept(ctx context.Context, invitation models.Invitation, name, hashed string) (models.User, error) {
	claimed, err := model.Query[models.Invitation]().
		Where("id", "=", invitation.ID).
		WhereNull("accepted_at").
		Update(ctx, db.Values{"accepted_at": date.Now(ctx)})
	if err != nil {
		return models.User{}, err
	}
	if claimed == 0 {
		return models.User{}, errInvalid
	}

	user := models.User{Name: name, Email: invitation.Email, Password: hashed}
	if err := model.Create(ctx, &user); err != nil {
		if db.IsUniqueViolation(err) {
			return models.User{}, errInvalid
		}

		return models.User{}, err
	}

	member := models.UserGroupMember{UserGroupID: invitation.UserGroupID, UserID: user.ID, Role: models.RoleMember}
	if err := model.Create(ctx, &member); err != nil {
		return models.User{}, err
	}

	return user, nil
}

// findUsable returns the pending invitation for the route's token, or
// errInvalid when there's none or its email already has an account.
func findUsable(r *web.Request) (models.Invitation, error) {
	invitation, err := models.FindPendingInvitation(r, r.PathValue("token"))
	if db.IsNotFound(err) {
		return models.Invitation{}, errInvalid
	}
	if err != nil {
		return models.Invitation{}, err
	}

	taken, err := model.Query[models.User]().Where("email", "=", invitation.Email).Exists(r)
	if err != nil {
		return models.Invitation{}, err
	}
	if taken {
		return models.Invitation{}, errInvalid
	}

	return invitation, nil
}

// failInvalid renders the same "invalid or expired" page, with a 404, for
// every unusable link, and fails the request for any other error.
func failInvalid(err error) *web.Response {
	if errors.Is(err, errInvalid) {
		return inertia.Render("Invitations/Invalid").WithStatus(http.StatusNotFound)
	}

	return web.Fail(err)
}
