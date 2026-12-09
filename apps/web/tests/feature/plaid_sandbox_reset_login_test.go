package feature_test

import (
	"testing"

	"go.laravel.com/crypt"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"

	"app/models"
	"app/tests"
)

const resetLoginURL = "sandbox.plaid.com/sandbox/item/reset_login"

func TestSandboxResetLoginCommand(t *testing.T) {
	client := tests.New(t)
	item := newSyncItem(t, client, func(i *models.PlaidItem) {
		i.InstitutionName = linkedInstitution
		i.AccessToken = crypt.NewEncrypted(linkedAccessToken)
	})
	fake := httpclienttest.New(client).
		Respond(resetLoginURL, httpclienttest.JSON(map[string]any{"reset_login": true, "request_id": "r"})).
		PreventStrayRequests()

	client.Command("plaid:sandbox-reset-login --item=" + item.ID.String()).
		AssertSuccessful().
		AssertErrorOutputContains(linkedInstitution + " now requires a new login").
		AssertErrorOutputMissing(linkedAccessToken).
		AssertOutputMissing(linkedAccessToken)

	fake.AssertSentCount(1)
	fake.AssertSent(func(req *httpclienttest.Request) bool {
		return req.URL == "https://"+resetLoginURL && req.Data()["access_token"] == linkedAccessToken
	})
}

func TestSandboxResetLoginCommandRefusesProduction(t *testing.T) {
	cases := map[string]struct {
		plaidEnv, itemEnv string
	}{
		"production mode":                    {plaidEnv: "production", itemEnv: "sandbox"},
		"production item":                    {plaidEnv: "sandbox", itemEnv: "production"},
		"production item in production mode": {plaidEnv: "production", itemEnv: "production"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			client := tests.New(t, laraveltest.Env(map[string]string{"PLAID_ENV": c.plaidEnv}))
			item := newSyncItem(t, client, func(i *models.PlaidItem) { i.Environment = c.itemEnv })
			fake := httpclienttest.New(client).PreventStrayRequests()

			client.Command("plaid:sandbox-reset-login --item=" + item.ID.String()).
				AssertFailed().
				AssertErrorOutputContains("Sandbox only")

			fake.AssertNothingSent()
		})
	}
}

func TestSandboxResetLoginCommandRejectsUnknownItem(t *testing.T) {
	for name, args := range map[string]string{
		"missing":   "",
		"malformed": " --item=not-a-uuid",
		"unknown":   " --item=0193b7a0-7c3e-7d2a-9f1b-3c4d5e6f7a8b",
	} {
		t.Run(name, func(t *testing.T) {
			client := tests.New(t)
			fake := httpclienttest.New(client).PreventStrayRequests()

			client.Command("plaid:sandbox-reset-login" + args).AssertFailed()

			fake.AssertNothingSent()
		})
	}
}
