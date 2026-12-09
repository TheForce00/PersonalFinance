package feature_test

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/queuetest"
	"go.laravel.com/webtest"

	"app/jobs"
	"app/models"
	"app/tests"
)

const (
	webhookPath   = "/api/webhooks/plaid"
	webhookKeyURL = "sandbox.plaid.com/webhook_verification_key/get"
	webhookKeyID  = "kid-invented-1"
)

// webhookKey is the ES256 key pair a test plays Plaid with.
func webhookKey(t *testing.T) *ecdsa.PrivateKey {
	t.Helper()

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}

	return key
}

// webhookKeyAnswer is Plaid's /webhook_verification_key/get answer for the
// public half of key. expiredAt is nil for a current key.
func webhookKeyAnswer(t *testing.T, key *ecdsa.PrivateKey, expiredAt any) httpclienttest.Answer {
	t.Helper()

	point, err := key.PublicKey.Bytes()
	if err != nil {
		t.Fatal(err)
	}

	return httpclienttest.JSON(map[string]any{
		"key": map[string]any{
			"alg": "ES256", "created_at": 1765000000, "crv": "P-256", "expired_at": expiredAt,
			"kid": webhookKeyID, "kty": "EC", "use": "sig",
			"x": base64.RawURLEncoding.EncodeToString(point[1:33]),
			"y": base64.RawURLEncoding.EncodeToString(point[33:]),
		},
		"request_id": "req-key",
	})
}

// fakeWebhookKey makes Plaid hand out key's public half.
func fakeWebhookKey(t *testing.T, client *laraveltest.Client, key *ecdsa.PrivateKey) *httpclienttest.Fake {
	t.Helper()

	return httpclienttest.New(client).
		Respond(webhookKeyURL, webhookKeyAnswer(t, key, nil)).
		PreventStrayRequests()
}

// signWebhook returns the Plaid-Verification header Plaid would send with
// body, signed by key and issued at iat.
func signWebhook(t *testing.T, key *ecdsa.PrivateKey, body []byte, iat time.Time) string {
	t.Helper()

	sum := sha256.Sum256(body)
	token := jwt.NewWithClaims(jwt.SigningMethodES256, jwt.MapClaims{
		"iat":                 iat.Unix(),
		"request_body_sha256": hex.EncodeToString(sum[:]),
	})
	token.Header["kid"] = webhookKeyID

	signed, err := token.SignedString(key)
	if err != nil {
		t.Fatal(err)
	}

	return signed
}

func postWebhook(client *laraveltest.Client, header string, body []byte) *webtest.Response {
	if header != "" {
		client = client.WithHeader("Plaid-Verification", header)
	}

	return client.PostBody(webhookPath, "application/json", body)
}

// sendWebhook posts body signed by key, issued now.
func sendWebhook(t *testing.T, client *laraveltest.Client, key *ecdsa.PrivateKey, body string) *webtest.Response {
	t.Helper()

	return postWebhook(client, signWebhook(t, key, []byte(body), client.Now()), []byte(body))
}

func syncUpdatesBody(itemID string) string {
	return `{"webhook_type":"TRANSACTIONS","webhook_code":"SYNC_UPDATES_AVAILABLE","item_id":"` + itemID +
		`","initial_update_complete":true,"historical_update_complete":true,"environment":"sandbox"}`
}

func itemWebhookBody(code, itemID string) string {
	return `{"webhook_type":"ITEM","webhook_code":"` + code + `","item_id":"` + itemID + `","environment":"sandbox"}`
}

func itemErrorBody(itemID, errorCode string) string {
	return `{"webhook_type":"ITEM","webhook_code":"ERROR","item_id":"` + itemID + `","error":{"error_type":"ITEM_ERROR",` +
		`"error_code":"` + errorCode + `","error_message":"invented message","display_message":null,"request_id":"req-wh"},"environment":"sandbox"}`
}

func webhookItem(t *testing.T, client *laraveltest.Client, with ...func(*models.PlaidItem)) models.PlaidItem {
	t.Helper()

	owner, group := createOwner(t, client)

	return createItem(client, owner, group, with...)
}

func assertItemState(t *testing.T, client *laraveltest.Client, item models.PlaidItem, status, lastError string) {
	t.Helper()

	got := reloadItem(t, client, item)
	if got.Status != status {
		t.Errorf("status = %q, want %q", got.Status, status)
	}
	gotError := ""
	if got.LastError != nil {
		gotError = *got.LastError
	}
	if gotError != lastError {
		t.Errorf("last_error = %q, want %q", gotError, lastError)
	}
}

func assertWarning(t *testing.T, client *laraveltest.Client, item models.PlaidItem, warning string) {
	t.Helper()

	got := reloadItem(t, client, item)
	gotWarning := ""
	if got.Warning != nil {
		gotWarning = *got.Warning
	}
	if gotWarning != warning {
		t.Errorf("warning = %q, want %q", gotWarning, warning)
	}
	if (got.WarningAt != nil) != (warning != "") {
		t.Errorf("warning_at = %v, want it set only with a warning", got.WarningAt)
	}
}

func TestWebhookRejectsMissingSignature(t *testing.T) {
	client := tests.New(t)
	key := webhookKey(t)
	fake := fakeWebhookKey(t, client, key)
	queued := queuetest.New(client)
	item := webhookItem(t, client)

	postWebhook(client, "", []byte(syncUpdatesBody(item.ItemID))).AssertUnauthorized()

	queued.AssertNothingPushed()
	fake.AssertNothingSent()
}

func TestWebhookRejectsBadSignature(t *testing.T) {
	client := tests.New(t)
	fakeWebhookKey(t, client, webhookKey(t))
	queued := queuetest.New(client)
	item := webhookItem(t, client)

	// Signed by a key that isn't Plaid's.
	sendWebhook(t, client, webhookKey(t), syncUpdatesBody(item.ItemID)).AssertUnauthorized()

	queued.AssertNothingPushed()
}

func TestWebhookRejectsTamperedBody(t *testing.T) {
	client := tests.New(t)
	key := webhookKey(t)
	fakeWebhookKey(t, client, key)
	queued := queuetest.New(client)
	item := webhookItem(t, client)
	other := webhookItem(t, client)

	header := signWebhook(t, key, []byte(syncUpdatesBody(item.ItemID)), client.Now())
	postWebhook(client, header, []byte(syncUpdatesBody(other.ItemID))).AssertUnauthorized()

	queued.AssertNothingPushed()
}

func TestWebhookRejectsOldToken(t *testing.T) {
	client := tests.New(t).Freeze()
	key := webhookKey(t)
	fakeWebhookKey(t, client, key)
	queued := queuetest.New(client)
	item := webhookItem(t, client)
	body := []byte(syncUpdatesBody(item.ItemID))

	postWebhook(client, signWebhook(t, key, body, client.Now().Add(-6*time.Minute)), body).AssertUnauthorized()
	queued.AssertNothingPushed()

	// The same token is rejected once its 5 minutes have passed.
	header := signWebhook(t, key, body, client.Now())
	client.Travel(5*time.Minute + time.Second)
	postWebhook(client, header, body).AssertUnauthorized()
	queued.AssertNothingPushed()
}

func TestWebhookRejectsFutureToken(t *testing.T) {
	client := tests.New(t).Freeze()
	key := webhookKey(t)
	fakeWebhookKey(t, client, key)
	queued := queuetest.New(client)
	item := webhookItem(t, client)
	body := []byte(syncUpdatesBody(item.ItemID))

	postWebhook(client, signWebhook(t, key, body, client.Now().Add(6*time.Minute)), body).AssertUnauthorized()

	queued.AssertNothingPushed()
}

func TestWebhookRejectsTokenWithoutIssuedAtOrKeyID(t *testing.T) {
	client := tests.New(t)
	key := webhookKey(t)
	fakeWebhookKey(t, client, key)
	queued := queuetest.New(client)
	item := webhookItem(t, client)
	body := []byte(syncUpdatesBody(item.ItemID))
	sum := sha256.Sum256(body)

	noIat := jwt.NewWithClaims(jwt.SigningMethodES256, jwt.MapClaims{"request_body_sha256": hex.EncodeToString(sum[:])})
	noIat.Header["kid"] = webhookKeyID
	signed, err := noIat.SignedString(key)
	if err != nil {
		t.Fatal(err)
	}
	postWebhook(client, signed, body).AssertUnauthorized()

	noKid := jwt.NewWithClaims(jwt.SigningMethodES256, jwt.MapClaims{"iat": client.Now().Unix(), "request_body_sha256": hex.EncodeToString(sum[:])})
	signed, err = noKid.SignedString(key)
	if err != nil {
		t.Fatal(err)
	}
	postWebhook(client, signed, body).AssertUnauthorized()

	queued.AssertNothingPushed()
}

func TestWebhookRejectsOtherAlgorithms(t *testing.T) {
	client := tests.New(t)
	fake := fakeWebhookKey(t, client, webhookKey(t))
	queued := queuetest.New(client)
	item := webhookItem(t, client)
	body := []byte(syncUpdatesBody(item.ItemID))
	sum := sha256.Sum256(body)
	claims := jwt.MapClaims{"iat": client.Now().Unix(), "request_body_sha256": hex.EncodeToString(sum[:])}

	hmac := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	hmac.Header["kid"] = webhookKeyID
	signed, err := hmac.SignedString([]byte("invented-shared-secret"))
	if err != nil {
		t.Fatal(err)
	}
	postWebhook(client, signed, body).AssertUnauthorized()

	none := jwt.NewWithClaims(jwt.SigningMethodNone, claims)
	none.Header["kid"] = webhookKeyID
	signed, err = none.SignedString(jwt.UnsafeAllowNoneSignatureType)
	if err != nil {
		t.Fatal(err)
	}
	postWebhook(client, signed, body).AssertUnauthorized()

	queued.AssertNothingPushed()
	fake.AssertNothingSent()
}

func TestWebhookRejectsExpiredKey(t *testing.T) {
	client := tests.New(t).Freeze()
	key := webhookKey(t)
	httpclienttest.New(client).
		Respond(webhookKeyURL, webhookKeyAnswer(t, key, client.Now().Add(-time.Hour).Unix())).
		PreventStrayRequests()
	queued := queuetest.New(client)
	item := webhookItem(t, client)

	sendWebhook(t, client, key, syncUpdatesBody(item.ItemID)).AssertUnauthorized()

	queued.AssertNothingPushed()
}

func TestWebhookRejectsOversizedBody(t *testing.T) {
	client := tests.New(t)
	key := webhookKey(t)
	fake := fakeWebhookKey(t, client, key)
	queued := queuetest.New(client)
	item := webhookItem(t, client)

	body := `{"webhook_type":"TRANSACTIONS","webhook_code":"SYNC_UPDATES_AVAILABLE","item_id":"` + item.ItemID +
		`","padding":"` + strings.Repeat("x", 64<<10) + `"}`
	sendWebhook(t, client, key, body).AssertStatus(http.StatusRequestEntityTooLarge)

	queued.AssertNothingPushed()
	fake.AssertNothingSent()
}

func TestSyncUpdatesAvailableDispatchesSync(t *testing.T) {
	client := tests.New(t)
	key := webhookKey(t)
	fake := fakeWebhookKey(t, client, key)
	queued := queuetest.New(client)
	item := webhookItem(t, client)

	sendWebhook(t, client, key, syncUpdatesBody(item.ItemID)).AssertOK().AssertHeaderMissing("Set-Cookie")

	queued.AssertPushedTimes[jobs.SyncItem](1)
	queued.AssertPushed(func(job queuetest.Job[jobs.SyncItem]) bool { return job.Job.PlaidItemID == item.ID })

	// The key is cached: a second webhook doesn't fetch it again.
	sendWebhook(t, client, key, syncUpdatesBody(item.ItemID)).AssertOK()
	queued.AssertPushedTimes[jobs.SyncItem](2)
	fake.AssertSentCount(1)
	fake.AssertSent(func(req *httpclienttest.Request) bool { return req.Data()["key_id"] == webhookKeyID })
}

func TestItemLoginRequiredWebhookMarksItem(t *testing.T) {
	client := tests.New(t)
	key := webhookKey(t)
	fakeWebhookKey(t, client, key)
	queued := queuetest.New(client)
	item := webhookItem(t, client)

	sendWebhook(t, client, key, itemErrorBody(item.ItemID, "ITEM_LOGIN_REQUIRED")).AssertOK()

	assertItemState(t, client, item, models.ItemLoginRequired, "ITEM_LOGIN_REQUIRED")
	queued.AssertNothingPushed()
}

func TestOtherItemErrorWebhookMarksItemError(t *testing.T) {
	client := tests.New(t)
	key := webhookKey(t)
	fakeWebhookKey(t, client, key)
	queuetest.New(client)
	item := webhookItem(t, client)

	sendWebhook(t, client, key, itemErrorBody(item.ItemID, "INSTITUTION_NOT_RESPONDING")).AssertOK()

	assertItemState(t, client, item, models.ItemError, "INSTITUTION_NOT_RESPONDING")
}

func TestPendingExpirationAndRevokedWebhooks(t *testing.T) {
	client := tests.New(t)
	key := webhookKey(t)
	fakeWebhookKey(t, client, key)
	queued := queuetest.New(client)
	expiring := webhookItem(t, client)
	disconnecting := webhookItem(t, client)
	revoked := webhookItem(t, client)

	sendWebhook(t, client, key, itemWebhookBody("PENDING_EXPIRATION", expiring.ItemID)).AssertOK()
	sendWebhook(t, client, key, itemWebhookBody("PENDING_DISCONNECT", disconnecting.ItemID)).AssertOK()
	sendWebhook(t, client, key, itemWebhookBody("USER_PERMISSION_REVOKED", revoked.ItemID)).AssertOK()

	assertItemState(t, client, expiring, models.ItemActive, "")
	assertWarning(t, client, expiring, "PENDING_EXPIRATION")
	assertItemState(t, client, disconnecting, models.ItemActive, "")
	assertWarning(t, client, disconnecting, "PENDING_DISCONNECT")
	assertItemState(t, client, revoked, models.ItemError, "USER_PERMISSION_REVOKED")
	assertWarning(t, client, revoked, "")
	queued.AssertNothingPushed()
}

func TestUserAccountRevokedWebhookWarnsAndKeepsItemActive(t *testing.T) {
	client := tests.New(t).FreezeSecond()
	key := webhookKey(t)
	fakeWebhookKey(t, client, key)
	queued := queuetest.New(client)
	item := webhookItem(t, client)

	sendWebhook(t, client, key, itemWebhookBody("USER_ACCOUNT_REVOKED", item.ItemID)).AssertOK()

	assertItemState(t, client, item, models.ItemActive, "")
	assertWarning(t, client, item, "USER_ACCOUNT_REVOKED")
	if got := reloadItem(t, client, item); got.WarningAt == nil || !got.WarningAt.Equal(client.Now()) {
		t.Errorf("warning_at = %v, want %v", got.WarningAt, client.Now())
	}
	queued.AssertNothingPushed()
}

// Plaid sends PENDING_EXPIRATION about a week ahead, so the warning has to
// outlast the syncs in between, which clear last_error.
func TestWebhookWarningSurvivesSuccessfulSync(t *testing.T) {
	client := tests.New(t)
	key := webhookKey(t)
	httpclienttest.New(client).
		Respond(webhookKeyURL, webhookKeyAnswer(t, key, nil)).
		Respond(syncURL, syncPage{Added: []plaidTx{coffee("tx-after-warning")}, Next: "c1"}.answer()).
		PreventStrayRequests()
	queuetest.New(client)
	item := webhookItem(t, client)

	sendWebhook(t, client, key, itemWebhookBody("PENDING_EXPIRATION", item.ItemID)).AssertOK()
	syncNow(t, client, item)

	synced := reloadItem(t, client, item)
	if synced.LastSyncedAt == nil {
		t.Fatal("the sync didn't run")
	}
	assertItemState(t, client, item, models.ItemActive, "")
	assertWarning(t, client, item, "PENDING_EXPIRATION")
}

func TestAccountsPageShowsWebhookWarning(t *testing.T) {
	client := tests.New(t)
	owner, group := createOwner(t, client)
	createItem(client, owner, group, func(i *models.PlaidItem) {
		i.Warning = new("PENDING_EXPIRATION")
		i.WarningAt = new(client.Now())
	})

	client.ActingAs(&owner).Get("/accounts").
		AssertOK().
		AssertProp("items.0.warning", "PENDING_EXPIRATION").
		AssertProp("items.0.status", models.ItemActive)
}

func TestReconnectedClearsWebhookWarning(t *testing.T) {
	client := tests.New(t)
	owner, group := createOwner(t, client)
	item := createItem(client, owner, group, func(i *models.PlaidItem) {
		i.Warning = new("PENDING_DISCONNECT")
		i.WarningAt = new(client.Now())
	})
	httpclienttest.New(client).PreventStrayRequests()
	queued := queuetest.New(client)

	client.ActingAs(&owner).Post("/plaid/items/"+item.ID.String()+"/reconnected", nil).AssertRedirect("/accounts")

	assertItemState(t, client, item, models.ItemActive, "")
	assertWarning(t, client, item, "")
	queued.AssertPushed(func(job queuetest.Job[jobs.SyncItem]) bool { return job.Job.PlaidItemID == item.ID })
}

func TestLoginRepairedWebhookReactivatesItem(t *testing.T) {
	client := tests.New(t)
	key := webhookKey(t)
	fakeWebhookKey(t, client, key)
	queued := queuetest.New(client)
	lastError := "ITEM_LOGIN_REQUIRED"
	item := webhookItem(t, client, func(i *models.PlaidItem) {
		i.Status = models.ItemLoginRequired
		i.LastError = &lastError
		i.Warning = new("PENDING_EXPIRATION")
		i.WarningAt = new(client.Now())
	})

	sendWebhook(t, client, key, itemWebhookBody("LOGIN_REPAIRED", item.ItemID)).AssertOK()

	assertItemState(t, client, item, models.ItemActive, "")
	assertWarning(t, client, item, "")
	queued.AssertPushed(func(job queuetest.Job[jobs.SyncItem]) bool { return job.Job.PlaidItemID == item.ID })
}

func TestUnknownItemOrTypeIsAcknowledged(t *testing.T) {
	client := tests.New(t)
	key := webhookKey(t)
	fakeWebhookKey(t, client, key)
	queued := queuetest.New(client)
	item := webhookItem(t, client)
	removed := webhookItem(t, client, func(i *models.PlaidItem) { i.Status = models.ItemRemoved })
	production := webhookItem(t, client, func(i *models.PlaidItem) { i.Environment = "production" })

	sendWebhook(t, client, key, syncUpdatesBody("item-nobody-has")).AssertOK()
	sendWebhook(t, client, key, itemErrorBody("item-nobody-has", "ITEM_LOGIN_REQUIRED")).AssertOK()
	sendWebhook(t, client, key, `{"webhook_type":"HOLDINGS","webhook_code":"DEFAULT_UPDATE","item_id":"`+item.ItemID+`"}`).AssertOK()
	sendWebhook(t, client, key, itemWebhookBody("NEW_ACCOUNTS_AVAILABLE", item.ItemID)).AssertOK()
	sendWebhook(t, client, key, syncUpdatesBody(removed.ItemID)).AssertOK()
	sendWebhook(t, client, key, itemErrorBody(removed.ItemID, "ITEM_LOGIN_REQUIRED")).AssertOK()
	sendWebhook(t, client, key, syncUpdatesBody(production.ItemID)).AssertOK()
	sendWebhook(t, client, key, itemErrorBody(production.ItemID, "ITEM_LOGIN_REQUIRED")).AssertOK()

	queued.AssertNothingPushed()
	assertItemState(t, client, item, models.ItemActive, "")
	assertItemState(t, client, removed, models.ItemRemoved, "")
	assertItemState(t, client, production, models.ItemActive, "")
}
