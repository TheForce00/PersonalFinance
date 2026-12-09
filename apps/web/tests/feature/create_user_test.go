package feature_test

import (
	"testing"

	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"app/models"
	"app/tests"
)

func TestCreateUserCommand(t *testing.T) {
	client := tests.New(t)

	client.Command("user:create --name=Owner --email=owner@example.test --password=correct-horse-battery").
		AssertSuccessful()

	client.AssertDatabaseHas("users", map[string]any{"email": "owner@example.test", "name": "Owner"})
	client.AssertDatabaseMissing("users", map[string]any{"password": "correct-horse-battery"})
	client.AssertDatabaseHas("user_groups", map[string]any{"name": "Owner's group"})

	user, err := model.Query[models.User]().Where("email", "=", "owner@example.test").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	group, err := model.Query[models.UserGroup]().Where("name", "=", "Owner's group").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	client.AssertDatabaseHas("user_group_members", map[string]any{
		"user_id":       user.ID,
		"user_group_id": group.ID,
		"role":          models.RoleOwner,
	})

	client.Post("/login", credentials("owner@example.test", "correct-horse-battery")).
		AssertRedirect("/").
		AssertAuthenticatedAs(&user)
}

func TestCreateUserRejectsDuplicateEmail(t *testing.T) {
	client := tests.New(t)
	client.Command("user:create --name=Owner --email=owner@example.test --password=correct-horse-battery").
		AssertSuccessful()

	client.Command("user:create --name=Other --email=OWNER@example.test --password=another-long-password").
		AssertFailed().
		AssertErrorOutputContains("already")

	client.AssertDatabaseCount("users", 1)
	client.AssertDatabaseCount("user_groups", 1)
}

func TestCreateUserRejectsShortPassword(t *testing.T) {
	client := tests.New(t)

	client.Command("user:create --name=Owner --email=owner@example.test --password=short").
		AssertFailed().
		AssertErrorOutputContains("12")

	client.AssertDatabaseCount("users", 0)
}

func TestCreateUserPromptsWhenFlagsMissing(t *testing.T) {
	client := tests.New(t)

	client.Command("user:create",
		laraveltest.Answer("Name", "Prompted Owner"),
		laraveltest.Answer("Email address", "prompted@example.test"),
		laraveltest.Answer("Password (at least 12 characters)", "correct-horse-battery"),
	).AssertSuccessful()

	client.AssertDatabaseHas("users", map[string]any{"email": "prompted@example.test", "name": "Prompted Owner"})
	client.AssertDatabaseHas("user_groups", map[string]any{"name": "Prompted Owner's group"})
}
