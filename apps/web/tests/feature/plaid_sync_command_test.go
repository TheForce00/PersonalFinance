package feature_test

import (
	"testing"
	"uuid"

	"go.laravel.com/crypt"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"

	"app/models"
	"app/tests"
)

func TestPlaidSyncCommand(t *testing.T) {
	client := tests.New(t)
	newSyncItem(t, client, func(i *models.PlaidItem) { i.InstitutionName = linkedInstitution })
	fakeSync(client, syncPage{Added: []plaidTx{coffee("txn-1"), coffee("txn-2"), coffee("txn-3")}, Next: "cursor-1"}.answer())

	client.Command("plaid:sync").
		AssertSuccessful().
		AssertOutputContains(linkedInstitution).
		AssertOutputContains("added 3, modified 0, removed 0").
		AssertOutputContains(historyComplete)

	client.AssertDatabaseCount("transactions", 3)
}

func TestPlaidSyncCommandSingleItem(t *testing.T) {
	client := tests.New(t)
	newSyncItem(t, client, func(i *models.PlaidItem) { i.InstitutionName = "First Otter Bank" })
	wanted := newSyncItem(t, client, func(i *models.PlaidItem) {
		i.InstitutionName = linkedInstitution
		i.AccessToken = crypt.NewEncrypted(linkedAccessToken)
	})
	fake := fakeSync(client, syncPage{Added: []plaidTx{coffee("txn-1")}, Next: "cursor-1"}.answer())

	client.Command("plaid:sync --item=" + wanted.ID.String()).
		AssertSuccessful().
		AssertOutputContains(linkedInstitution + ": added 1").
		AssertOutputMissing("First Otter Bank")

	fake.AssertSentCount(1)
	fake.AssertSent(func(req *httpclienttest.Request) bool { return req.Data()["access_token"] == linkedAccessToken })
}

func TestPlaidSyncCommandRejectsUnknownItem(t *testing.T) {
	for name, id := range map[string]string{"malformed": "not-a-uuid", "unknown": uuid.NewV7().String()} {
		t.Run(name, func(t *testing.T) {
			client := tests.New(t)
			newSyncItem(t, client)
			fake := httpclienttest.New(client).PreventStrayRequests()

			client.Command("plaid:sync --item=" + id).
				AssertFailed().
				AssertErrorOutputContains(id)

			fake.AssertNothingSent()
		})
	}
}

func TestPlaidSyncCommandSkipsInactiveAndOtherEnvironmentItems(t *testing.T) {
	client := tests.New(t)
	newSyncItem(t, client, func(i *models.PlaidItem) {
		i.InstitutionName = "First Otter Bank"
		i.Status = models.ItemLoginRequired
	})
	newSyncItem(t, client, func(i *models.PlaidItem) {
		i.InstitutionName = linkedInstitution
		i.Environment = "production"
	})
	fake := httpclienttest.New(client).PreventStrayRequests()

	client.Command("plaid:sync").
		AssertSuccessful().
		AssertOutputContains("First Otter Bank: skipped (status login_required)").
		AssertOutputContains(linkedInstitution + ": skipped (linked in production, PLAID_ENV is sandbox)")

	fake.AssertNothingSent()
}

func TestPlaidSyncCommandContinuesAfterPlaidError(t *testing.T) {
	client := tests.New(t)
	failing := newSyncItem(t, client, func(i *models.PlaidItem) {
		i.InstitutionName = "First Otter Bank"
		i.AccessToken = crypt.NewEncrypted("access-sandbox-failing")
	})
	newSyncItem(t, client, func(i *models.PlaidItem) { i.InstitutionName = linkedInstitution })
	page := syncPage{Added: []plaidTx{coffee("txn-1")}, Next: "cursor-1"}.answer()
	httpclienttest.New(client).
		Respond(syncURL, httpclienttest.AnswerFunc(func(req *httpclienttest.Request) httpclienttest.Answer {
			if req.Data()["access_token"] == "access-sandbox-failing" {
				return plaidError("INSTITUTION_ERROR", "INSTITUTION_DOWN")
			}

			return page
		})).
		PreventStrayRequests()

	client.Command("plaid:sync").
		AssertFailed().
		AssertErrorOutputContains("First Otter Bank: failed (INSTITUTION_ERROR INSTITUTION_DOWN)").
		AssertErrorOutputMissing("invented").
		AssertOutputContains(linkedInstitution + ": added 1")

	if saved := reloadItem(t, client, failing); saved.LastError == nil || *saved.LastError != "INSTITUTION_DOWN" {
		t.Errorf("last_error = %v, want INSTITUTION_DOWN", saved.LastError)
	}
	client.AssertDatabaseCount("transactions", 1)
}

func TestPlaidSyncCommandWithoutPlaidEnvFails(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"PLAID_ENV": "staging"}))
	newSyncItem(t, client)
	fake := httpclienttest.New(client).PreventStrayRequests()

	client.Command("plaid:sync").
		AssertFailed().
		AssertErrorOutputContains("Plaid is not configured")

	fake.AssertNothingSent()
}
