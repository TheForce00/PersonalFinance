package feature_test

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"net/url"
	"strings"
	"testing"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"app/database/factories"
	"app/groups"
	"app/models"
	"app/tests"
)

const spouseEmail = "spouse@example.test"

// createOwner creates a user who owns a new user group.
func createOwner(t *testing.T, client *laraveltest.Client) (models.User, models.UserGroup) {
	t.Helper()

	owner := client.Create(factories.User)
	group, err := groups.CreateForUser(client.Context(), &owner, owner.Name+"'s group")
	if err != nil {
		t.Fatal(err)
	}

	return owner, group
}

// createMember creates a user with the member role in group.
func createMember(t *testing.T, client *laraveltest.Client, group models.UserGroup) models.User {
	t.Helper()

	user := client.Create(factories.User)
	member := models.UserGroupMember{UserGroupID: group.ID, UserID: user.ID, Role: models.RoleMember}
	if err := model.Create(client.Context(), &member); err != nil {
		t.Fatal(err)
	}

	return user
}

// invite creates an invitation as owner and returns the one-time link's path.
func invite(t *testing.T, client *laraveltest.Client, owner *models.User, email string) string {
	t.Helper()

	link := client.ActingAs(owner).Post("/invitations", url.Values{"email": {email}}).
		AssertOK().
		AssertInertia("Members/Index").
		Flash[string]("invite_url")

	appURL := config.From(client.Context()).App.URL
	path, ok := strings.CutPrefix(link, appURL)
	if !ok || !strings.HasPrefix(path, "/invitations/accept/") {
		t.Fatalf("invite_url = %q, want %s/invitations/accept/<token>", link, appURL)
	}

	return path
}

func tokenOf(path string) string {
	return strings.TrimPrefix(path, "/invitations/accept/")
}

func findInvitation(t *testing.T, client *laraveltest.Client, email string) models.Invitation {
	t.Helper()

	invitation, err := model.Query[models.Invitation]().Where("email", "=", email).First(client.Context())
	if err != nil {
		t.Fatal(err)
	}

	return invitation
}

func acceptForm(name, password string) url.Values {
	return url.Values{"name": {name}, "password": {password}, "password_confirmation": {password}}
}

func TestMembersListsGroupUsersAndPendingInvitations(t *testing.T) {
	client := tests.New(t)
	owner, group := createOwner(t, client)
	member := createMember(t, client, group)
	outsider, _ := createOwner(t, client)
	invite(t, client, &owner, spouseEmail)
	invite(t, client, &outsider, "outsider-friend@example.test")

	client.ActingAs(&owner).Get("/members").
		AssertOK().
		AssertInertia("Members/Index").
		AssertProp("members.0.email", owner.Email).
		AssertProp("members.0.role", models.RoleOwner).
		AssertProp("members.1.email", member.Email).
		AssertProp("members.1.role", models.RoleMember).
		AssertProp("invitations.0.email", spouseEmail).
		AssertProp("can.invite", true).
		AssertPropMissing("invitations.0.token_hash").
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Count("members", 2).Count("invitations", 1).Etc()
		}).
		AssertDontSee(outsider.Email).
		AssertDontSee("outsider-friend@example.test").
		AssertDontSee("token_hash")
}

func TestMembersHidesExpiredAndAcceptedInvitations(t *testing.T) {
	client := tests.New(t)
	owner, _ := createOwner(t, client)
	invite(t, client, &owner, "expired@example.test")
	client.Travel(8 * 24 * time.Hour)
	path := invite(t, client, &owner, spouseEmail)
	client.NewBrowser().Post(path, acceptForm("Spouse", testPassword))

	client.ActingAs(&owner).Get("/members").
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Count("members", 2).Count("invitations", 0).Etc()
		})
}

func TestMembersPageRequiresAuth(t *testing.T) {
	client := tests.New(t)

	client.Get("/members").AssertRedirect("/login")
}

func TestCreateInvitationShowsLinkOnce(t *testing.T) {
	client := tests.New(t).FreezeSecond()
	owner, group := createOwner(t, client)

	link := client.ActingAs(&owner).From("/members").Post("/invitations", url.Values{"email": {spouseEmail}}).
		AssertRedirect("/members").
		AssertInertia("Members/Index").
		AssertFlash("success", "Invitation created — copy the link below. It's shown only once.").
		Flash[string]("invite_url")

	appURL := config.From(client.Context()).App.URL
	if !strings.HasPrefix(link, appURL+"/invitations/accept/") {
		t.Fatalf("invite_url = %q, want prefix %q", link, appURL+"/invitations/accept/")
	}
	token := tokenOf(strings.TrimPrefix(link, appURL))

	invitation := findInvitation(t, client, spouseEmail)
	sum := sha256.Sum256([]byte(token))
	if invitation.TokenHash != hex.EncodeToString(sum[:]) {
		t.Fatalf("token_hash = %q, want the SHA-256 of the token", invitation.TokenHash)
	}
	if invitation.TokenHash == token {
		t.Fatal("the invitation stores the token itself")
	}
	if invitation.UserGroupID != group.ID || invitation.InvitedByID != owner.ID {
		t.Fatalf("invitation belongs to group %s by %s, want %s by %s", invitation.UserGroupID, invitation.InvitedByID, group.ID, owner.ID)
	}
	if want := client.Now().Add(7 * 24 * time.Hour); !invitation.ExpiresAt.Equal(want) {
		t.Fatalf("expires_at = %s, want %s", invitation.ExpiresAt, want)
	}

	client.ActingAs(&owner).Get("/members").AssertFlashMissing("invite_url")
}

func TestCreateInvitationNormalizesEmail(t *testing.T) {
	client := tests.New(t)
	owner, _ := createOwner(t, client)

	client.ActingAs(&owner).Post("/invitations", url.Values{"email": {"  Spouse@Example.TEST "}}).AssertOK()

	client.AssertDatabaseHas("invitations", db.Values{"email": spouseEmail})
}

func TestCreateInvitationRequiresAuth(t *testing.T) {
	client := tests.New(t)

	client.Post("/invitations", url.Values{"email": {spouseEmail}}).AssertRedirect("/login")

	client.AssertDatabaseEmpty("invitations")
}

func TestCreateInvitationValidatesEmail(t *testing.T) {
	client := tests.New(t)
	owner, _ := createOwner(t, client)

	client.ActingAs(&owner).From("/members").Post("/invitations", url.Values{"email": {"not-an-email"}}).
		AssertInvalid("email")

	client.AssertDatabaseEmpty("invitations")
}

func TestCreateInvitationRejectsExistingUserEmail(t *testing.T) {
	client := tests.New(t)
	owner, _ := createOwner(t, client)
	existing := client.Create(factories.User)

	client.ActingAs(&owner).From("/members").Post("/invitations", url.Values{"email": {" " + strings.ToUpper(existing.Email) + " "}}).
		AssertInvalid("email")

	client.AssertDatabaseEmpty("invitations")
}

func TestCreateInvitationRejectsDuplicatePendingInvitation(t *testing.T) {
	client := tests.New(t)
	owner, _ := createOwner(t, client)
	invite(t, client, &owner, spouseEmail)

	client.ActingAs(&owner).From("/members").Post("/invitations", url.Values{"email": {"SPOUSE@example.test"}}).
		AssertInvalid("email").
		AssertInvalidMessage("email", "already has a pending invitation")
	client.AssertDatabaseCount("invitations", 1)

	// Once the first invitation expires, the owner may invite the same address again.
	client.Travel(8 * 24 * time.Hour)
	invite(t, client, &owner, spouseEmail)
	client.AssertDatabaseCount("invitations", 2)
}

func TestOnlyOwnersCanInviteOrRevoke(t *testing.T) {
	client := tests.New(t)
	owner, group := createOwner(t, client)
	member := createMember(t, client, group)
	invite(t, client, &owner, spouseEmail)
	invitation := findInvitation(t, client, spouseEmail)

	client.ActingAs(&member).Get("/members").AssertOK().AssertProp("can.invite", false)
	client.ActingAs(&member).Post("/invitations", url.Values{"email": {"friend@example.test"}}).AssertForbidden()
	client.ActingAs(&member).Delete("/invitations/" + invitation.ID.String()).AssertForbidden()

	client.AssertDatabaseCount("invitations", 1)
	client.AssertModelExists(&invitation)
}

func TestRevokeInvitation(t *testing.T) {
	client := tests.New(t)
	owner, _ := createOwner(t, client)
	path := invite(t, client, &owner, spouseEmail)
	invitation := findInvitation(t, client, spouseEmail)

	client.ActingAs(&owner).From("/members").Delete("/invitations/"+invitation.ID.String()).
		AssertRedirect("/members").
		AssertFlash("success", "Invitation revoked.")

	client.AssertModelMissing(&invitation)
	client.NewBrowser().Get(path).AssertNotFound().AssertInertia("Invitations/Invalid")
}

func TestRevokeInvitationOfAnotherGroupIsNotFound(t *testing.T) {
	client := tests.New(t)
	owner, _ := createOwner(t, client)
	other, _ := createOwner(t, client)
	invite(t, client, &owner, spouseEmail)
	invitation := findInvitation(t, client, spouseEmail)

	client.ActingAs(&other).Delete("/invitations/" + invitation.ID.String()).AssertNotFound()
	client.ActingAs(&other).Delete("/invitations/not-a-uuid").AssertNotFound()

	client.AssertModelExists(&invitation)
}

func TestAcceptValidInvitation(t *testing.T) {
	client := tests.New(t)
	owner, group := createOwner(t, client)
	path := invite(t, client, &owner, spouseEmail)
	guest := client.NewBrowser()
	cookie := config.From(client.Context()).Session.Cookie

	before := guest.Get(path).
		AssertOK().
		AssertInertia("Invitations/Accept").
		AssertProp("email", spouseEmail).
		Cookie(cookie)

	// Redirects to "/" come back as a bare absolute URL (see TestLoginWithValidCredentials).
	after := guest.WithoutRedirects().Post(path, acceptForm("Sam Spouse", testPassword)).
		AssertRedirect("/").
		Cookie(cookie)

	user, err := model.Query[models.User]().Where("email", "=", spouseEmail).First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if user.Name != "Sam Spouse" {
		t.Fatalf("name = %q, want %q", user.Name, "Sam Spouse")
	}
	client.AssertDatabaseHas("user_group_members", db.Values{
		"user_group_id": group.ID,
		"user_id":       user.ID,
		"role":          models.RoleMember,
	})
	if invitation := findInvitation(t, client, spouseEmail); invitation.AcceptedAt == nil {
		t.Fatal("accepted_at is not set")
	}
	if before == nil || after == nil || before.Value == after.Value {
		t.Fatal("the session ID was not regenerated when the invitee logged in")
	}

	guest.Get("/").
		AssertOK().
		AssertInertia("Dashboard").
		AssertAuthenticatedAs(&user).
		AssertFlash("success", "Welcome, Sam Spouse!")

	// The new account logs in with the password it chose.
	client.NewBrowser().Post("/login", credentials(spouseEmail, testPassword)).AssertAuthenticatedAs(&user)
}

func TestAcceptInvitationValidatesInput(t *testing.T) {
	client := tests.New(t)
	owner, _ := createOwner(t, client)
	path := invite(t, client, &owner, spouseEmail)
	guest := client.NewBrowser()

	guest.From(path).Post(path, url.Values{"password": {"short"}, "password_confirmation": {"short"}}).
		AssertInvalid("name", "password").
		AssertGuest()
	guest.From(path).Post(path, url.Values{"name": {"Sam"}, "password": {testPassword}, "password_confirmation": {"something-else-entirely"}}).
		AssertInvalid("password").
		AssertGuest()

	client.AssertDatabaseMissing("users", db.Values{"email": spouseEmail})
	if invitation := findInvitation(t, client, spouseEmail); invitation.AcceptedAt != nil {
		t.Fatal("a failed accept marked the invitation accepted")
	}
}

func TestAcceptExpiredInvitation(t *testing.T) {
	client := tests.New(t)
	owner, _ := createOwner(t, client)
	path := invite(t, client, &owner, spouseEmail)
	client.Travel(8 * 24 * time.Hour)
	guest := client.NewBrowser()

	guest.Get(path).AssertNotFound().AssertInertia("Invitations/Invalid")
	guest.Post(path, acceptForm("Sam", testPassword)).AssertNotFound().AssertInertia("Invitations/Invalid").AssertGuest()

	client.AssertDatabaseMissing("users", db.Values{"email": spouseEmail})
}

func TestInvitationCannotBeReused(t *testing.T) {
	client := tests.New(t)
	owner, _ := createOwner(t, client)
	path := invite(t, client, &owner, spouseEmail)
	guest := client.NewBrowser()

	guest.WithoutRedirects().Post(path, acceptForm("Sam", testPassword)).AssertRedirect("/")
	guest.Post("/logout", nil).AssertGuest()

	guest.Get(path).AssertNotFound().AssertInertia("Invitations/Invalid")
	guest.Post(path, acceptForm("Mallory", "another-long-password")).AssertNotFound().AssertGuest()

	client.AssertDatabaseCount("users", 2)
}

func TestTamperedTokenIsInvalid(t *testing.T) {
	client := tests.New(t)
	owner, _ := createOwner(t, client)
	path := invite(t, client, &owner, spouseEmail)

	last := path[len(path)-1]
	swap := byte('A')
	if last == 'A' {
		swap = 'B'
	}
	tampered := path[:len(path)-1] + string(swap)

	client.NewBrowser().Get(tampered).AssertNotFound().AssertInertia("Invitations/Invalid")
	client.NewBrowser().Get("/invitations/accept/not-a-token").AssertNotFound().AssertInertia("Invitations/Invalid")
}

func TestAcceptFailsWhenEmailWasRegisteredAfterInvite(t *testing.T) {
	client := tests.New(t)
	owner, group := createOwner(t, client)
	path := invite(t, client, &owner, spouseEmail)
	existing := createUserWithPassword(t, client)
	if _, err := model.Query[models.User]().Where("id", "=", existing.ID).Update(client.Context(), db.Values{"email": spouseEmail}); err != nil {
		t.Fatal(err)
	}
	guest := client.NewBrowser()

	guest.Get(path).AssertNotFound().AssertInertia("Invitations/Invalid")
	guest.Post(path, acceptForm("Mallory", "another-long-password")).AssertNotFound().AssertGuest()

	client.AssertDatabaseMissing("user_group_members", db.Values{"user_group_id": group.ID, "user_id": existing.ID})
	// The existing account still logs in with its own password, not the one posted above.
	client.NewBrowser().Post("/login", credentials(spouseEmail, testPassword)).AssertAuthenticatedAs(&existing)
}

func TestInvitationTokenEntropy(t *testing.T) {
	client := tests.New(t)
	owner, _ := createOwner(t, client)

	first := tokenOf(invite(t, client, &owner, spouseEmail))
	second := tokenOf(invite(t, client, &owner, "friend@example.test"))

	raw, err := base64.RawURLEncoding.DecodeString(first)
	if err != nil {
		t.Fatalf("token %q is not unpadded base64url: %v", first, err)
	}
	if len(raw) != 32 {
		t.Fatalf("token decodes to %d bytes, want 32", len(raw))
	}
	if first == second {
		t.Fatal("two invitations got the same token")
	}
}
