package feature_test

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"

	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/numeric"
	"go.laravel.com/queuetest"
	"go.laravel.com/schema"
	"go.laravel.com/webtest"

	"app/banksync"
	"app/database/factories"
	"app/jobs"
	"app/models"
	"app/tests"
)

// Invented Plaid values for the link flow.
const (
	linkedAccessToken = "access-sandbox-aaaaaaaa-1111-2222-3333-444444444444"
	linkedItemID      = "item-platypus-1"
	linkedAccountID   = "acc-platypus-checking"
	linkedInstitution = "First Platypus Bank"
)

const (
	exchangeURL = "sandbox.plaid.com/item/public_token/exchange"
	itemGetURL  = "sandbox.plaid.com/item/get"
	accountsURL = "sandbox.plaid.com/accounts/get"
)

func exchangeResponse(token string) httpclienttest.Answer {
	return httpclienttest.JSON(map[string]any{"access_token": token, "item_id": linkedItemID, "request_id": "req-ex"})
}

// fakeLink fakes the three Plaid calls that storing a new item makes.
func fakeLink(client *laraveltest.Client) *httpclienttest.Fake {
	return httpclienttest.New(client).
		Respond(exchangeURL, exchangeResponse(linkedAccessToken)).
		Respond(itemGetURL, httpclienttest.Text(`{"item":{"item_id":"`+linkedItemID+`","institution_id":"ins_109508","institution_name":"`+linkedInstitution+`","error":null},"request_id":"req-item"}`)).
		Respond(accountsURL, httpclienttest.Text(`{"accounts":[
			{"account_id":"`+linkedAccountID+`","balances":{"current":110.25,"available":100.5,"limit":null,"iso_currency_code":"USD"},"mask":"0000","name":"Plaid Checking","official_name":"Plaid Gold Standard 0% Interest Checking","type":"depository","subtype":"checking"},
			{"account_id":"acc-platypus-card","balances":{"current":410,"available":null,"limit":2000,"iso_currency_code":"USD"},"mask":"3333","name":"Plaid Credit Card","official_name":null,"type":"credit","subtype":"credit card"}
		],"request_id":"req-acc"}`)).
		PreventStrayRequests()
}

// logBuffer collects an app's log output; requests log from their own
// goroutines.
type logBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *logBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.buf.Write(p)
}

func (b *logBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.buf.String()
}

// captureLogs sends slog's default logger, which the app's code logs to, to
// a buffer until the test ends. It changes a global, so the test must not
// run in parallel.
func captureLogs(t *testing.T) *logBuffer {
	logs := &logBuffer{}
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(logs, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })

	return logs
}

func linkForm() url.Values {
	return url.Values{
		"public_token":     {"public-sandbox-invented"},
		"institution_id":   {"ins_109508"},
		"institution_name": {linkedInstitution},
	}
}

// createItem creates a Plaid item in the owner's group.
func createItem(client *laraveltest.Client, owner models.User, group models.UserGroup, with ...func(*models.PlaidItem)) models.PlaidItem {
	return client.Create(factories.PlaidItem.Recycle(owner, group), with...)
}

func findItem(t *testing.T, client *laraveltest.Client, itemID string) models.PlaidItem {
	t.Helper()

	item, err := model.Query[models.PlaidItem]().WhereEq("item_id", itemID).First(client.Context())
	if err != nil {
		t.Fatal(err)
	}

	return item
}

func TestAccountsPageShowsItemsAndSlots(t *testing.T) {
	client := tests.New(t)
	owner, group := createOwner(t, client)
	item := createItem(client, owner, group, func(i *models.PlaidItem) {
		i.InstitutionName = linkedInstitution
		i.AccessToken = crypt.NewEncrypted(linkedAccessToken)
	})
	client.Create(factories.Account.For("plaid_item", item), func(a *models.Account) {
		a.Name = "Plaid Checking"
		a.Mask = "0000"
	})

	client.ActingAs(&owner).Get("/accounts").
		AssertOK().
		AssertInertia("Accounts/Index").
		AssertProp("slots.used", 0).
		AssertProp("slots.limit", 10).
		AssertProp("plaid_env", "sandbox").
		AssertProp("items.0.institution_name", linkedInstitution).
		AssertProp("items.0.status", models.ItemActive).
		AssertProp("items.0.accounts.0.name", "Plaid Checking").
		AssertProp("items.0.accounts.0.mask", "0000").
		AssertDontSee("access-sandbox").
		AssertDontSee("access_token")
}

func TestAccountsPageFormatsBalancesWithTwoDecimals(t *testing.T) {
	client := tests.New(t)
	owner, group := createOwner(t, client)
	item := createItem(client, owner, group)
	client.Create(factories.Account.For("plaid_item", item), func(a *models.Account) {
		a.CurrentBalance = new(numeric.MustParse("110.50"))
		a.AvailableBalance = nil
	})

	client.ActingAs(&owner).Get("/accounts").
		AssertProp("items.0.accounts.0.current_balance", "110.50").
		AssertProp("items.0.accounts.0.available_balance", nil)
}

func TestAccountsPageRequiresAuth(t *testing.T) {
	client := tests.New(t)

	client.Get("/accounts").AssertRedirect("/login")
}

func TestLinkTokenEndpoint(t *testing.T) {
	client := tests.New(t)
	owner, _ := createOwner(t, client)
	fake := httpclienttest.New(client).
		Respond("sandbox.plaid.com/link/token/create", httpclienttest.JSON(map[string]any{
			"link_token": "link-sandbox-abc", "request_id": "req-1",
		})).
		PreventStrayRequests()

	client.ActingAs(&owner).PostJSON("/plaid/link-token", nil).
		AssertOK().
		AssertJSONPath("link_token", "link-sandbox-abc")

	fake.AssertSent(func(req *httpclienttest.Request) bool {
		user, _ := req.Data()["user"].(map[string]any)

		return req.URL == "https://sandbox.plaid.com/link/token/create" && user["client_user_id"] == owner.ID.String()
	})
}

func TestLinkTokenRequiresAuth(t *testing.T) {
	client := tests.New(t)
	fake := httpclienttest.New(client).PreventStrayRequests()

	client.PostJSON("/plaid/link-token", nil).AssertUnauthorized()

	fake.AssertNothingSent()
}

func TestLinkTokenBlockedWhenProductionSlotsExhausted(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"PLAID_ENV": "production"}))
	owner, group := createOwner(t, client)
	other, otherGroup := createOwner(t, client)
	production := func(i *models.PlaidItem) { i.Environment = "production" }
	for range 6 {
		createItem(client, owner, group, production)
	}
	for range 2 {
		createItem(client, owner, group, production, func(i *models.PlaidItem) { i.Status = models.ItemRemoved })
	}
	// The Trial cap is per Plaid account, so other groups' items count too.
	for range 2 {
		createItem(client, other, otherGroup, production)
	}
	createItem(client, owner, group) // sandbox items don't count
	fake := httpclienttest.New(client).PreventStrayRequests()

	used, err := banksync.SlotsUsed(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if used != 10 {
		t.Fatalf("SlotsUsed = %d, want 10", used)
	}

	client.ActingAs(&owner).PostJSON("/plaid/link-token", nil).
		AssertUnprocessable().
		AssertJSONPath("errors.slots.0", "All 10 Plaid Trial connections are used. Linking another bank needs a paid Plaid plan.")

	fake.AssertNothingSent()

	client.ActingAs(&owner).Get("/accounts").
		AssertProp("plaid_env", "production").
		AssertProp("slots.used", 10).
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Count("items", 9).Etc()
		})
}

func TestLinkTokenAllowedWithFreeProductionSlot(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"PLAID_ENV": "production"}))
	owner, group := createOwner(t, client)
	for range 9 {
		createItem(client, owner, group, func(i *models.PlaidItem) { i.Environment = "production" })
	}
	httpclienttest.New(client).
		Respond("production.plaid.com/link/token/create", httpclienttest.JSON(map[string]any{"link_token": "link-production-abc"})).
		PreventStrayRequests()

	client.ActingAs(&owner).PostJSON("/plaid/link-token", nil).
		AssertOK().
		AssertJSONPath("link_token", "link-production-abc")
}

func TestLinkTokenWarnsWhenInstitutionAlreadyLinked(t *testing.T) {
	client := tests.New(t)
	owner, group := createOwner(t, client)
	platypus := func(i *models.PlaidItem) {
		i.InstitutionID = "ins_109508"
		i.InstitutionName = linkedInstitution
	}
	createItem(client, owner, group, platypus)
	createItem(client, owner, group, platypus, func(i *models.PlaidItem) { i.Status = models.ItemError })
	createItem(client, owner, group, func(i *models.PlaidItem) {
		i.InstitutionID = "ins_removed"
		i.Status = models.ItemRemoved
	})
	other, otherGroup := createOwner(t, client)
	createItem(client, other, otherGroup, func(i *models.PlaidItem) { i.InstitutionID = "ins_other_group" })

	// Each bank is listed once, with its name for the production pre-flight.
	client.ActingAs(&owner).Get("/accounts").
		AssertProp("linked_institutions", []any{map[string]any{"id": "ins_109508", "name": linkedInstitution}}).
		AssertDontSee("ins_other_group")
}

func TestLinkTokenWithoutKeysShowsError(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"PLAID_CLIENT_ID": ""}))
	owner, _ := createOwner(t, client)
	fake := httpclienttest.New(client).PreventStrayRequests()

	client.ActingAs(&owner).PostJSON("/plaid/link-token", nil).
		AssertServiceUnavailable().
		AssertJSONPathWhere("message", func(message string) bool {
			return strings.Contains(message, "Plaid is not configured")
		})

	fake.AssertNothingSent()
}

func TestLinkTokenWithInvalidPlaidEnvShowsError(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"PLAID_ENV": "staging"}))
	owner, _ := createOwner(t, client)
	fake := httpclienttest.New(client).PreventStrayRequests()

	client.ActingAs(&owner).PostJSON("/plaid/link-token", nil).AssertServiceUnavailable()
	client.ActingAs(&owner).Post("/plaid/items", linkForm()).
		AssertRedirect("/accounts").
		AssertFlash("error", "Plaid is not configured: check PLAID_ENV, PLAID_CLIENT_ID and the matching secret in .env.")

	fake.AssertNothingSent()
	client.AssertDatabaseEmpty("plaid_items")
}

func TestLinkTokenPlaidErrorIsBadGateway(t *testing.T) {
	client := tests.New(t)
	owner, _ := createOwner(t, client)
	httpclienttest.New(client).
		Respond("sandbox.plaid.com/link/token/create", httpclienttest.JSON(map[string]any{
			"error_type": "INVALID_INPUT", "error_code": "INVALID_FIELD", "error_message": "bad", "request_id": "r",
		}).WithStatus(http.StatusBadRequest)).
		PreventStrayRequests()

	client.ActingAs(&owner).PostJSON("/plaid/link-token", nil).
		AssertStatus(http.StatusBadGateway).
		AssertJSONPath("message", "Plaid didn't accept the request. Try again in a minute.")
}

func TestStoreExchangesAndSavesItem(t *testing.T) {
	client := tests.New(t)
	owner, group := createOwner(t, client)
	fake := fakeLink(client)
	queued := queuetest.New(client)

	client.ActingAs(&owner).Post("/plaid/items", linkForm()).
		AssertRedirect("/accounts").
		AssertFlash("success", "Linked First Platypus Bank. Importing up to 2 years of history — this can take a while.")

	client.AssertDatabaseHas("plaid_items", db.Values{
		"item_id":          linkedItemID,
		"user_group_id":    group.ID,
		"user_id":          owner.ID,
		"environment":      "sandbox",
		"status":           models.ItemActive,
		"institution_id":   "ins_109508",
		"institution_name": linkedInstitution,
	})
	client.AssertDatabaseMissing("plaid_items", db.Values{"access_token": linkedAccessToken})
	item := findItem(t, client, linkedItemID)
	if item.AccessToken.Value != linkedAccessToken {
		t.Errorf("stored access token doesn't decrypt to the exchanged one")
	}

	client.AssertDatabaseCount("accounts", 2)
	client.AssertDatabaseHas("accounts", db.Values{
		"plaid_account_id":  linkedAccountID,
		"plaid_item_id":     item.ID,
		"user_group_id":     group.ID,
		"user_id":           owner.ID,
		"source":            models.SourcePlaid,
		"name":              "Plaid Checking",
		"mask":              "0000",
		"type":              "depository",
		"subtype":           "checking",
		"iso_currency_code": "USD",
	})

	fake.AssertSent(func(req *httpclienttest.Request) bool {
		return req.URL == "https://"+exchangeURL && req.Data()["public_token"] == "public-sandbox-invented"
	})
	queued.AssertPushed(func(job queuetest.Job[jobs.SyncItem]) bool {
		return job.Job.PlaidItemID == item.ID
	})
}

func TestStoreByMemberKeepsItemInGroup(t *testing.T) {
	client := tests.New(t)
	_, group := createOwner(t, client)
	member := createMember(t, client, group)
	fakeLink(client)
	queuetest.New(client)

	client.ActingAs(&member).Post("/plaid/items", linkForm()).AssertRedirect("/accounts")

	client.AssertDatabaseHas("plaid_items", db.Values{"item_id": linkedItemID, "user_group_id": group.ID, "user_id": member.ID})
	client.AssertDatabaseHas("accounts", db.Values{"plaid_account_id": linkedAccountID, "user_group_id": group.ID, "user_id": member.ID})
}

func TestStoreValidatesPublicToken(t *testing.T) {
	client := tests.New(t)
	owner, _ := createOwner(t, client)
	fake := httpclienttest.New(client).PreventStrayRequests()

	client.ActingAs(&owner).From("/accounts").Post("/plaid/items", url.Values{}).AssertInvalid("public_token")

	fake.AssertNothingSent()
}

func TestStoreKeepsItemWithoutInstitutionMetadata(t *testing.T) {
	client := tests.New(t)
	owner, _ := createOwner(t, client)
	fakeLink(client)
	queuetest.New(client)

	client.ActingAs(&owner).Post("/plaid/items", url.Values{"public_token": {"public-sandbox-invented"}}).
		AssertRedirect("/accounts")

	client.AssertDatabaseHas("plaid_items", db.Values{"item_id": linkedItemID, "institution_name": linkedInstitution})
}

func TestStoreExchangeErrorFlashesError(t *testing.T) {
	client := tests.New(t)
	owner, _ := createOwner(t, client)
	httpclienttest.New(client).
		Respond(exchangeURL, httpclienttest.JSON(map[string]any{
			"error_type": "INVALID_INPUT", "error_code": "INVALID_PUBLIC_TOKEN", "error_message": "expired", "request_id": "r",
		}).WithStatus(http.StatusBadRequest)).
		PreventStrayRequests()
	queued := queuetest.New(client)

	client.ActingAs(&owner).Post("/plaid/items", linkForm()).
		AssertRedirect("/accounts").
		AssertFlash("error", "Plaid didn't accept the request. Try again in a minute.")

	client.AssertDatabaseEmpty("plaid_items")
	queued.AssertNothingPushed()
}

func TestStoreKeepsItemWhenAccountsCantBeLoaded(t *testing.T) {
	client := tests.New(t)
	owner, _ := createOwner(t, client)
	httpclienttest.New(client).
		Respond(exchangeURL, exchangeResponse(linkedAccessToken)).
		Respond(itemGetURL, httpclienttest.Status(http.StatusServiceUnavailable)).
		Respond(accountsURL, httpclienttest.Status(http.StatusServiceUnavailable)).
		PreventStrayRequests()
	queued := queuetest.New(client)

	client.ActingAs(&owner).Post("/plaid/items", linkForm()).
		AssertRedirect("/accounts").
		AssertFlash("success", "Linked First Platypus Bank. Importing up to 2 years of history — this can take a while.")

	item := findItem(t, client, linkedItemID)
	client.AssertDatabaseEmpty("accounts")
	queued.AssertPushed(func(job queuetest.Job[jobs.SyncItem]) bool { return job.Job.PlaidItemID == item.ID })
}

func TestRelinkingAnItemClearsItsWebhookWarning(t *testing.T) {
	client := tests.New(t)
	owner, group := createOwner(t, client)
	item := createItem(client, owner, group, func(i *models.PlaidItem) {
		i.ItemID = linkedItemID
		i.Warning = new("PENDING_EXPIRATION")
		i.WarningAt = new(client.Now())
	})
	fakeLink(client)
	queuetest.New(client)

	client.ActingAs(&owner).Post("/plaid/items", linkForm()).AssertRedirect("/accounts")

	client.AssertDatabaseHas("plaid_items", db.Values{"id": item.ID, "warning": nil, "warning_at": nil})
}

func TestExchangeIsIdempotentOnItemID(t *testing.T) {
	client := tests.New(t)
	owner, _ := createOwner(t, client)
	httpclienttest.New(client).
		Respond(exchangeURL, httpclienttest.NewSequence(
			exchangeResponse(linkedAccessToken),
			exchangeResponse("access-sandbox-bbbbbbbb-1111-2222-3333-444444444444"),
		)).
		Respond(itemGetURL, httpclienttest.Text(`{"item":{"item_id":"`+linkedItemID+`","institution_id":"ins_109508","institution_name":"`+linkedInstitution+`","error":null}}`)).
		Respond(accountsURL, httpclienttest.Text(`{"accounts":[{"account_id":"`+linkedAccountID+`","balances":{"current":1,"available":null,"limit":null,"iso_currency_code":"USD"},"mask":"0000","name":"Plaid Checking","type":"depository","subtype":"checking"}]}`)).
		PreventStrayRequests()
	queuetest.New(client)

	client.ActingAs(&owner).Post("/plaid/items", linkForm()).AssertRedirect("/accounts")
	first := findItem(t, client, linkedItemID)
	client.ActingAs(&owner).Post("/plaid/items", linkForm()).AssertRedirect("/accounts")

	client.AssertDatabaseCount("plaid_items", 1)
	client.AssertDatabaseCount("accounts", 1)
	item := findItem(t, client, linkedItemID)
	if item.ID != first.ID {
		t.Errorf("item id changed from %s to %s", first.ID, item.ID)
	}
	if item.AccessToken.Value != "access-sandbox-bbbbbbbb-1111-2222-3333-444444444444" {
		t.Error("the second exchange didn't replace the access token")
	}
}

func TestStoreRejectsItemOfAnotherGroup(t *testing.T) {
	client := tests.New(t)
	owner, _ := createOwner(t, client)
	other, otherGroup := createOwner(t, client)
	theirs := createItem(client, other, otherGroup, func(i *models.PlaidItem) {
		i.ItemID = linkedItemID
		i.InstitutionName = "Their Bank"
		i.AccessToken = crypt.NewEncrypted("access-sandbox-theirs")
	})
	fakeLink(client)
	queued := queuetest.New(client)

	client.ActingAs(&owner).Post("/plaid/items", linkForm()).
		AssertRedirect("/accounts").
		AssertFlash("error", "This bank connection can't be added.").
		AssertDontSee("Their Bank")

	item := findItem(t, client, linkedItemID)
	if item.UserGroupID != otherGroup.ID || item.UserID != other.ID || item.ID != theirs.ID {
		t.Errorf("the other group's item moved to group %s, user %s", item.UserGroupID, item.UserID)
	}
	if item.AccessToken.Value != "access-sandbox-theirs" || item.InstitutionName != "Their Bank" {
		t.Error("the other group's item was overwritten")
	}
	client.AssertDatabaseEmpty("accounts")
	queued.AssertNothingPushed()
}

func TestReconnectUsesUpdateMode(t *testing.T) {
	client := tests.New(t)
	owner, group := createOwner(t, client)
	item := createItem(client, owner, group, func(i *models.PlaidItem) {
		i.Status = models.ItemLoginRequired
		i.LastError = new("ITEM_LOGIN_REQUIRED")
		i.InstitutionName = linkedInstitution
		i.AccessToken = crypt.NewEncrypted(linkedAccessToken)
	})
	fake := httpclienttest.New(client).
		Respond("sandbox.plaid.com/link/token/create", httpclienttest.JSON(map[string]any{"link_token": "link-sandbox-update"})).
		PreventStrayRequests()
	queued := queuetest.New(client)

	client.ActingAs(&owner).PostJSON("/plaid/items/"+item.ID.String()+"/link-token", nil).
		AssertOK().
		AssertExactJSON(map[string]any{"link_token": "link-sandbox-update"})

	fake.AssertSent(func(req *httpclienttest.Request) bool {
		data := req.Data()
		user, _ := data["user"].(map[string]any)
		_, products := data["products"]

		return data["access_token"] == linkedAccessToken && !products && user["client_user_id"] == owner.ID.String()
	})

	client.ActingAs(&owner).Post("/plaid/items/"+item.ID.String()+"/reconnected", nil).
		AssertRedirect("/accounts").
		AssertFlash("success", "Reconnected First Platypus Bank. Syncing now.")

	client.AssertDatabaseHas("plaid_items", db.Values{"id": item.ID, "status": models.ItemActive, "last_error": nil})
	queued.AssertPushed(func(job queuetest.Job[jobs.SyncItem]) bool { return job.Job.PlaidItemID == item.ID })
}

func TestRemovedItemCantReconnectOrSync(t *testing.T) {
	client := tests.New(t)
	owner, group := createOwner(t, client)
	item := createItem(client, owner, group, func(i *models.PlaidItem) { i.Status = models.ItemRemoved })
	fake := httpclienttest.New(client).PreventStrayRequests()
	queued := queuetest.New(client)
	path := "/plaid/items/" + item.ID.String()

	client.ActingAs(&owner).PostJSON(path+"/link-token", nil).AssertConflict()
	client.ActingAs(&owner).Post(path+"/reconnected", nil).AssertFlash("error", "This connection was removed. Link the bank again to use it.")
	client.ActingAs(&owner).Post(path+"/sync", nil).AssertFlash("error", "This connection was removed. Link the bank again to use it.")

	fake.AssertNothingSent()
	queued.AssertNothingPushed()
	client.AssertDatabaseHas("plaid_items", db.Values{"id": item.ID, "status": models.ItemRemoved})
}

func TestSyncNowDispatchesJob(t *testing.T) {
	client := tests.New(t)
	owner, group := createOwner(t, client)
	item := createItem(client, owner, group, func(i *models.PlaidItem) { i.InstitutionName = linkedInstitution })
	queued := queuetest.New(client)

	client.ActingAs(&owner).Post("/plaid/items/"+item.ID.String()+"/sync", nil).
		AssertRedirect("/accounts").
		AssertFlash("success", "Sync started for First Platypus Bank.")

	queued.AssertPushedTimes[jobs.SyncItem](1)
	queued.AssertPushed(func(job queuetest.Job[jobs.SyncItem]) bool { return job.Job.PlaidItemID == item.ID })
}

func TestSyncNowAsksToReconnectFirst(t *testing.T) {
	client := tests.New(t)
	owner, group := createOwner(t, client)
	item := createItem(client, owner, group, func(i *models.PlaidItem) {
		i.Status = models.ItemLoginRequired
		i.InstitutionName = linkedInstitution
	})
	queued := queuetest.New(client)

	client.ActingAs(&owner).Post("/plaid/items/"+item.ID.String()+"/sync", nil).
		AssertFlash("error", "First Platypus Bank needs you to sign in again. Use Reconnect first.")

	queued.AssertNothingPushed()
}

func TestRemoveItemCallsPlaidAndKeepsRow(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"PLAID_ENV": "production"}))
	owner, group := createOwner(t, client)
	item := createItem(client, owner, group, func(i *models.PlaidItem) {
		i.Environment = "production"
		i.InstitutionName = linkedInstitution
		i.AccessToken = crypt.NewEncrypted("access-production-invented")
	})
	account := client.Create(factories.Account.For("plaid_item", item))
	fake := httpclienttest.New(client).
		Respond("production.plaid.com/item/remove", httpclienttest.JSON(map[string]any{"request_id": "r"})).
		PreventStrayRequests()

	client.ActingAs(&owner).Delete("/plaid/items/"+item.ID.String()).
		AssertRedirect("/accounts").
		AssertFlash("success", "First Platypus Bank removed.")

	fake.AssertSent(func(req *httpclienttest.Request) bool {
		return req.URL == "https://production.plaid.com/item/remove" && req.Data()["access_token"] == "access-production-invented"
	})
	client.AssertDatabaseHas("plaid_items", db.Values{"id": item.ID, "status": models.ItemRemoved})
	client.AssertModelExists(&account)

	used, err := banksync.SlotsUsed(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if used != 1 {
		t.Errorf("SlotsUsed = %d after removing, want 1", used)
	}

	client.ActingAs(&owner).Get("/accounts").
		AssertProp("items.0.status", models.ItemRemoved).
		AssertProp("slots.used", 1)
}

func TestRemoveTreatsItemNotFoundAsRemoved(t *testing.T) {
	for _, code := range []string{"ITEM_NOT_FOUND", "INVALID_ACCESS_TOKEN"} {
		t.Run(code, func(t *testing.T) {
			client := tests.New(t)
			owner, group := createOwner(t, client)
			item := createItem(client, owner, group, func(i *models.PlaidItem) { i.InstitutionName = linkedInstitution })
			httpclienttest.New(client).
				Respond("sandbox.plaid.com/item/remove", httpclienttest.JSON(map[string]any{
					"error_type": "ITEM_ERROR", "error_code": code, "error_message": "gone", "request_id": "r",
				}).WithStatus(http.StatusBadRequest)).
				PreventStrayRequests()

			client.ActingAs(&owner).Delete("/plaid/items/"+item.ID.String()).
				AssertFlash("success", "First Platypus Bank removed.")

			client.AssertDatabaseHas("plaid_items", db.Values{"id": item.ID, "status": models.ItemRemoved})
		})
	}
}

func TestRemoveKeepsItemWhenPlaidFails(t *testing.T) {
	client := tests.New(t)
	owner, group := createOwner(t, client)
	item := createItem(client, owner, group)
	httpclienttest.New(client).
		Respond("sandbox.plaid.com/item/remove", httpclienttest.Status(http.StatusServiceUnavailable)).
		PreventStrayRequests()

	client.ActingAs(&owner).Delete("/plaid/items/"+item.ID.String()).
		AssertRedirect("/accounts").
		AssertFlash("error", "Plaid couldn't be reached. Try again in a minute.")

	client.AssertDatabaseHas("plaid_items", db.Values{"id": item.ID, "status": models.ItemActive})
}

func TestOtherUsersCannotSeeAccessTokens(t *testing.T) {
	client := tests.New(t)
	owner, group := createOwner(t, client)
	member := createMember(t, client, group)
	item := createItem(client, owner, group, func(i *models.PlaidItem) {
		i.AccessToken = crypt.NewEncrypted(linkedAccessToken)
		i.Status = models.ItemLoginRequired
	})
	client.Create(factories.Account.For("plaid_item", item))
	httpclienttest.New(client).
		Respond("sandbox.plaid.com/link/token/create", httpclienttest.JSON(map[string]any{"link_token": "link-sandbox-update"})).
		PreventStrayRequests()

	client.ActingAs(&member).Get("/accounts").
		AssertOK().
		AssertProp("items.0.id", item.ID.String()).
		AssertDontSee(linkedAccessToken).
		AssertDontSee("access_token").
		AssertDontSee("sync_cursor")
	client.ActingAs(&member).PostJSON("/plaid/items/"+item.ID.String()+"/link-token", nil).
		AssertOK().
		AssertDontSee(linkedAccessToken)
}

func TestHideAccount(t *testing.T) {
	client := tests.New(t)
	owner, group := createOwner(t, client)
	item := createItem(client, owner, group)
	account := client.Create(factories.Account.For("plaid_item", item))
	path := "/accounts/" + account.ID.String() + "/hidden"

	client.ActingAs(&owner).Patch(path, url.Values{"hidden": {"1"}}).
		AssertRedirect("/accounts").
		AssertFlash("success", "Account hidden.")
	client.AssertDatabaseHas("accounts", db.Values{"id": account.ID, "hidden": true})

	client.ActingAs(&owner).Patch(path, url.Values{"hidden": {"0"}}).
		AssertFlash("success", "Account shown.")
	client.AssertDatabaseHas("accounts", db.Values{"id": account.ID, "hidden": false})

	client.ActingAs(&owner).From("/accounts").Patch(path, url.Values{}).AssertInvalid("hidden")
}

func TestOtherGroupCannotTouchItemsOrAccounts(t *testing.T) {
	client := tests.New(t)
	owner, group := createOwner(t, client)
	item := createItem(client, owner, group, func(i *models.PlaidItem) {
		i.InstitutionName = linkedInstitution
		i.Status = models.ItemLoginRequired
	})
	account := client.Create(factories.Account.For("plaid_item", item), func(a *models.Account) { a.Name = "Owner Checking" })
	outsider, _ := createOwner(t, client)
	fake := httpclienttest.New(client).PreventStrayRequests()
	queued := queuetest.New(client)
	itemPath := "/plaid/items/" + item.ID.String()

	client.ActingAs(&outsider).Post(itemPath+"/sync", nil).AssertNotFound()
	client.ActingAs(&outsider).PostJSON(itemPath+"/link-token", nil).AssertNotFound()
	client.ActingAs(&outsider).Post(itemPath+"/reconnected", nil).AssertNotFound()
	client.ActingAs(&outsider).Delete(itemPath).AssertNotFound()
	client.ActingAs(&outsider).Patch("/accounts/"+account.ID.String()+"/hidden", url.Values{"hidden": {"1"}}).AssertNotFound()

	client.ActingAs(&outsider).Get("/accounts").
		AssertOK().
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Count("items", 0).Count("linked_institutions", 0).Etc()
		}).
		AssertDontSee(linkedInstitution).
		AssertDontSee("Owner Checking")

	fake.AssertNothingSent()
	queued.AssertNothingPushed()
	client.AssertDatabaseHas("plaid_items", db.Values{"id": item.ID, "status": models.ItemLoginRequired})
	client.AssertDatabaseHas("accounts", db.Values{"id": account.ID, "hidden": false})
}

func TestMalformedIDIs404(t *testing.T) {
	client := tests.New(t)
	owner, _ := createOwner(t, client)
	fake := httpclienttest.New(client).PreventStrayRequests()

	client.ActingAs(&owner).Post("/plaid/items/not-a-uuid/sync", nil).AssertNotFound()
	client.ActingAs(&owner).PostJSON("/plaid/items/not-a-uuid/link-token", nil).AssertNotFound()
	client.ActingAs(&owner).Post("/plaid/items/not-a-uuid/reconnected", nil).AssertNotFound()
	client.ActingAs(&owner).Delete("/plaid/items/not-a-uuid").AssertNotFound()
	client.ActingAs(&owner).Patch("/accounts/not-a-uuid/hidden", url.Values{"hidden": {"1"}}).AssertNotFound()

	fake.AssertNothingSent()
}

const otherEnvironmentError = "This connection belongs to Production. Switch PLAID_ENV to manage it."

// productionItemInSandbox creates a production item while the app runs
// against Sandbox (the default PLAID_ENV of tests.New).
func productionItemInSandbox(client *laraveltest.Client, owner models.User, group models.UserGroup, status string) models.PlaidItem {
	return createItem(client, owner, group, func(i *models.PlaidItem) {
		i.Environment = "production"
		i.Status = status
		i.InstitutionID = "ins_production"
		i.InstitutionName = linkedInstitution
		i.AccessToken = crypt.NewEncrypted("access-production-invented")
	})
}

func TestRemoveRefusesItemOfOtherEnvironment(t *testing.T) {
	client := tests.New(t)
	owner, group := createOwner(t, client)
	item := productionItemInSandbox(client, owner, group, models.ItemActive)
	fake := httpclienttest.New(client).PreventStrayRequests()

	client.ActingAs(&owner).Delete("/plaid/items/"+item.ID.String()).
		AssertRedirect("/accounts").
		AssertFlash("error", otherEnvironmentError)

	fake.AssertNothingSent()
	client.AssertDatabaseHas("plaid_items", db.Values{"id": item.ID, "status": models.ItemActive})
}

func TestSyncAndReconnectRefuseItemOfOtherEnvironment(t *testing.T) {
	client := tests.New(t)
	owner, group := createOwner(t, client)
	active := productionItemInSandbox(client, owner, group, models.ItemActive)
	needsLogin := productionItemInSandbox(client, owner, group, models.ItemLoginRequired)
	fake := httpclienttest.New(client).PreventStrayRequests()
	queued := queuetest.New(client)

	client.ActingAs(&owner).Post("/plaid/items/"+active.ID.String()+"/sync", nil).
		AssertRedirect("/accounts").
		AssertFlash("error", otherEnvironmentError)
	client.ActingAs(&owner).PostJSON("/plaid/items/"+needsLogin.ID.String()+"/link-token", nil).
		AssertConflict().
		AssertJSONPath("message", otherEnvironmentError)
	client.ActingAs(&owner).Post("/plaid/items/"+needsLogin.ID.String()+"/reconnected", nil).
		AssertRedirect("/accounts").
		AssertFlash("error", otherEnvironmentError)

	fake.AssertNothingSent()
	queued.AssertNothingPushed()
	client.AssertDatabaseHas("plaid_items", db.Values{"id": needsLogin.ID, "status": models.ItemLoginRequired})
}

func TestAccountsPageListsOtherEnvironmentItemsWithoutDuplicateWarnings(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"PLAID_ENV": "production"}))
	owner, group := createOwner(t, client)
	createItem(client, owner, group, func(i *models.PlaidItem) { i.InstitutionID = "ins_sandbox_bank" })
	createItem(client, owner, group, func(i *models.PlaidItem) {
		i.Environment = "production"
		i.InstitutionID = "ins_production_bank"
		i.InstitutionName = "Production Bank"
	})

	client.ActingAs(&owner).Get("/accounts").
		AssertProp("plaid_env", "production").
		AssertProp("linked_institutions", []any{map[string]any{"id": "ins_production_bank", "name": "Production Bank"}}).
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Count("items", 2).Etc()
		}).
		AssertProp("items.1.environment", "sandbox")
}

func TestErroredItemSyncAsksToReconnect(t *testing.T) {
	client := tests.New(t)
	owner, group := createOwner(t, client)
	item := createItem(client, owner, group, func(i *models.PlaidItem) {
		i.Status = models.ItemError
		i.LastError = new("USER_PERMISSION_REVOKED")
		i.InstitutionName = linkedInstitution
	})
	fake := httpclienttest.New(client).PreventStrayRequests()
	queued := queuetest.New(client)

	client.ActingAs(&owner).Post("/plaid/items/"+item.ID.String()+"/sync", nil).
		AssertRedirect("/accounts").
		AssertFlash("error", "First Platypus Bank stopped syncing after a Plaid error. Use Reconnect first.")

	fake.AssertNothingSent()
	queued.AssertNothingPushed()
	client.AssertDatabaseHas("plaid_items", db.Values{"id": item.ID, "status": models.ItemError})
}

func TestErroredItemCanReconnect(t *testing.T) {
	client := tests.New(t)
	owner, group := createOwner(t, client)
	item := createItem(client, owner, group, func(i *models.PlaidItem) {
		i.Status = models.ItemError
		i.LastError = new("USER_PERMISSION_REVOKED")
		i.InstitutionName = linkedInstitution
		i.AccessToken = crypt.NewEncrypted(linkedAccessToken)
	})
	httpclienttest.New(client).
		Respond("sandbox.plaid.com/link/token/create", httpclienttest.JSON(map[string]any{"link_token": "link-sandbox-update"})).
		PreventStrayRequests()
	queued := queuetest.New(client)
	path := "/plaid/items/" + item.ID.String()

	client.ActingAs(&owner).PostJSON(path+"/link-token", nil).
		AssertOK().
		AssertJSONPath("link_token", "link-sandbox-update")
	client.ActingAs(&owner).Post(path+"/reconnected", nil).
		AssertFlash("success", "Reconnected First Platypus Bank. Syncing now.")

	client.AssertDatabaseHas("plaid_items", db.Values{"id": item.ID, "status": models.ItemActive, "last_error": nil})
	queued.AssertPushed(func(job queuetest.Job[jobs.SyncItem]) bool { return job.Job.PlaidItemID == item.ID })
}

func TestAccountsPageShowsLastError(t *testing.T) {
	client := tests.New(t)
	owner, group := createOwner(t, client)
	createItem(client, owner, group, func(i *models.PlaidItem) { i.LastError = new("INSTITUTION_DOWN") })

	client.ActingAs(&owner).Get("/accounts").
		AssertProp("items.0.status", models.ItemActive).
		AssertProp("items.0.last_error", "INSTITUTION_DOWN")
}

func TestStoreReportsItemThatCouldNotBeSaved(t *testing.T) {
	client := tests.New(t)
	logs := captureLogs(t)
	owner, _ := createOwner(t, client)
	fakeLink(client)
	queued := queuetest.New(client)
	// Without the unique index on item_id the item's upsert fails every time,
	// as when the database stays locked, while reads still work.
	err := schema.Alter(client.Context(), "plaid_items", func(table *schema.Blueprint) {
		table.DropUnique("plaid_items_item_id_unique")
	})
	if err != nil {
		t.Fatal(err)
	}

	client.ActingAs(&owner).Post("/plaid/items", linkForm()).
		AssertRedirect("/accounts").
		AssertFlash("error", "The bank may be linked at Plaid, but the app couldn't save it. Try again in a minute; the server log has its Plaid item ID.")

	queued.AssertNothingPushed()
	if got := logs.String(); !strings.Contains(got, "level=ERROR") || !strings.Contains(got, "item_id="+linkedItemID) {
		t.Errorf("no error log with the Plaid item ID in:\n%s", got)
	}
	if strings.Contains(logs.String(), linkedAccessToken) {
		t.Error("the access token was logged")
	}
}

func TestStoreKeepsLinkWhenQueueFails(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"QUEUE_CONNECTION": "database"}))
	owner, _ := createOwner(t, client)
	fakeLink(client)
	// Without the jobs table every dispatch fails.
	if err := schema.Drop(client.Context(), "jobs"); err != nil {
		t.Fatal(err)
	}

	client.ActingAs(&owner).Post("/plaid/items", linkForm()).
		AssertRedirect("/accounts").
		AssertFlash("success", "Linked First Platypus Bank. The first import will start on the next scheduled sync.")

	client.AssertDatabaseHas("plaid_items", db.Values{"item_id": linkedItemID, "status": models.ItemActive})
}

func TestStoreRecordsItemErrorPlaidAlreadyReports(t *testing.T) {
	for code, status := range map[string]string{
		"ITEM_LOGIN_REQUIRED": models.ItemLoginRequired,
		"INSTITUTION_DOWN":    models.ItemActive,
	} {
		t.Run(code, func(t *testing.T) {
			client := tests.New(t)
			owner, _ := createOwner(t, client)
			httpclienttest.New(client).
				Respond(exchangeURL, exchangeResponse(linkedAccessToken)).
				Respond(itemGetURL, httpclienttest.Text(`{"item":{"item_id":"`+linkedItemID+`","institution_id":"ins_109508","institution_name":"`+linkedInstitution+`","error":{"error_type":"ITEM_ERROR","error_code":"`+code+`"}}}`)).
				Respond(accountsURL, httpclienttest.Text(`{"accounts":[]}`)).
				PreventStrayRequests()
			queuetest.New(client)

			client.ActingAs(&owner).Post("/plaid/items", linkForm()).AssertRedirect("/accounts")

			client.AssertDatabaseHas("plaid_items", db.Values{"item_id": linkedItemID, "status": status, "last_error": code})
		})
	}
}
