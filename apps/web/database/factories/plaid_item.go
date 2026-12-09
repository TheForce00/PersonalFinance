package factories

import (
	"context"
	"fmt"

	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/factory"
	"go.laravel.com/model"

	"app/models"
)

// PlaidItem makes an active sandbox item in a new user group, linked by a
// new user who owns the group. To put it in an existing group, recycle the
// group and one of its members: PlaidItem.Recycle(user, group).
var PlaidItem = factory.New(func(fake *factory.Faker) models.PlaidItem {
	return models.PlaidItem{
		Environment:     "sandbox",
		ItemID:          fake.Unique().Alphanumeric(37),
		AccessToken:     crypt.NewEncrypted("access-sandbox-" + fake.UUID()),
		InstitutionID:   fmt.Sprintf("ins_%d", fake.Number(100000, 999999)),
		InstitutionName: fake.Company() + " Bank",
	}
}).For("user_group", UserGroup).For("user", User).AfterCreating(joinGroup)

// joinGroup makes the item's user a member of the item's group, and fails
// when the user already belongs to another group.
func joinGroup(ctx context.Context, item *models.PlaidItem) error {
	member, _, err := model.FirstOrCreate[models.UserGroupMember](ctx,
		db.Values{"user_id": item.UserID},
		db.Values{"user_group_id": item.UserGroupID, "role": models.RoleOwner},
	)
	if err != nil {
		return err
	}
	if member.UserGroupID != item.UserGroupID {
		return fmt.Errorf("factories: user %s belongs to user group %s, not to the item's group %s: recycle the user's group too", item.UserID, member.UserGroupID, item.UserGroupID)
	}

	return nil
}
