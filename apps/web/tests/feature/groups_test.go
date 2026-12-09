package feature_test

import (
	"errors"
	"testing"

	"go.laravel.com/auth"

	"app/database/factories"
	"app/groups"
	"app/models"
	"app/tests"
)

func TestCreateForUserMakesTheUserOwner(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)

	group, err := groups.CreateForUser(client.Context(), &user, "Family")
	if err != nil {
		t.Fatal(err)
	}

	client.AssertDatabaseHas("user_groups", map[string]any{"id": group.ID, "name": "Family"})
	client.AssertDatabaseHas("user_group_members", map[string]any{
		"user_group_id": group.ID,
		"user_id":       user.ID,
		"role":          models.RoleOwner,
	})

	id, err := models.CurrentGroupID(auth.WithUser(client.Context(), &user))
	if err != nil {
		t.Fatal(err)
	}
	if id != group.ID {
		t.Fatalf("CurrentGroupID = %s, want %s", id, group.ID)
	}
}

func TestCurrentGroupIDFailsWithoutMembership(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)

	_, err := models.CurrentGroupID(auth.WithUser(client.Context(), &user))
	if !errors.Is(err, models.ErrNoGroup) {
		t.Fatalf("CurrentGroupID error = %v, want ErrNoGroup", err)
	}
}

func TestAUserBelongsToOneGroup(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)

	if _, err := groups.CreateForUser(client.Context(), &user, "First"); err != nil {
		t.Fatal(err)
	}
	if _, err := groups.CreateForUser(client.Context(), &user, "Second"); err == nil {
		t.Fatal("CreateForUser allowed a second membership for the same user")
	}

	client.AssertDatabaseCount("user_group_members", 1)
	client.AssertDatabaseMissing("user_groups", map[string]any{"name": "Second"})
}
