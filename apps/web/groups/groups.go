// Package groups manages user groups, the tenant boundary of the app.
package groups

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
)

// CreateForUser creates a user group named name with user as its owner. The
// group and the membership are written in one transaction (a savepoint when
// ctx is already in one).
func CreateForUser(ctx context.Context, user *models.User, name string) (models.UserGroup, error) {
	return db.TransactionValue(ctx, func(ctx context.Context) (models.UserGroup, error) {
		group := models.UserGroup{Name: name}
		if err := model.Create(ctx, &group); err != nil {
			return models.UserGroup{}, err
		}

		member := models.UserGroupMember{UserGroupID: group.ID, UserID: user.ID, Role: models.RoleOwner}
		if err := model.Create(ctx, &member); err != nil {
			return models.UserGroup{}, err
		}

		return group, nil
	})
}
