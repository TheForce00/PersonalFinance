package feature_test

import (
	"testing"

	"go.laravel.com/auth"

	"app/database/factories"
	"app/models"
	"app/tests"
)

func TestUsersGetTimeOrderedUUIDKeys(t *testing.T) {
	client := tests.New(t)

	user := client.Create(factories.User)

	if version := user.ID[6] >> 4; version != 7 {
		t.Fatalf("user ID %s is UUID version %d, want 7", user.ID, version)
	}
}

func TestAuthFindsUsersByUUID(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)

	found, err := auth.ModelUsers[models.User]{}.Find(client.Context(), user.AuthIdentifier())
	if err != nil {
		t.Fatal(err)
	}
	if found == nil || found.ID != user.ID {
		t.Fatalf("Find(%s) = %v, want the created user", user.AuthIdentifier(), found)
	}
}
