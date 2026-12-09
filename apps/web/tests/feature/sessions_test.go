package feature_test

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"uuid"

	"go.laravel.com/config"
	"go.laravel.com/hash"
	"go.laravel.com/laraveltest"

	"app/database/factories"
	"app/models"
	"app/tests"
)

const testPassword = "correct-horse-battery"

// createUserWithPassword creates a user whose password is testPassword.
func createUserWithPassword(t *testing.T, client *laraveltest.Client) models.User {
	t.Helper()

	hashed, err := hash.Make(client.Context(), testPassword)
	if err != nil {
		t.Fatal(err)
	}

	return client.Create(factories.User, func(u *models.User) { u.Password = hashed })
}

func credentials(email, password string) url.Values {
	return url.Values{"email": {email}, "password": {password}}
}

func TestGuestIsRedirectedToLogin(t *testing.T) {
	client := tests.New(t)

	client.Get("/").AssertRedirect("/login").AssertInertia("Auth/Login")
}

func TestLoginPageRenders(t *testing.T) {
	client := tests.New(t)

	client.Get("/login").AssertOK().AssertInertia("Auth/Login")
}

func TestLoginWithValidCredentials(t *testing.T) {
	client := tests.New(t)
	user := createUserWithPassword(t, client)

	// Redirects to the "dashboard" route at "/" come back as the absolute
	// URL "http://example.com" (no trailing slash), which the test client
	// follows with an empty path and gets a 404. So stop at the redirect and
	// visit "/" ourselves; browsers resolve that URL to "/".
	client.WithoutRedirects().Post("/login", credentials(user.Email, testPassword)).
		AssertRedirect("/").
		AssertAuthenticatedAs(&user)

	client.Get("/").
		AssertOK().
		AssertInertia("Dashboard").
		AssertProp("auth.user.name", user.Name).
		AssertFlash("success", "Welcome back, "+user.Name+".")
}

func TestLoginEmailIsCaseInsensitive(t *testing.T) {
	client := tests.New(t)
	user := createUserWithPassword(t, client)

	client.Post("/login", credentials(strings.ToUpper(user.Email), testPassword)).
		AssertRedirect("/").
		AssertAuthenticatedAs(&user)
}

func TestLoginWithWrongPassword(t *testing.T) {
	client := tests.New(t)
	user := createUserWithPassword(t, client)

	client.From("/login").Post("/login", credentials(user.Email, "wrong-password-123")).
		AssertRedirectBackWithErrors("email").
		AssertInvalid("email").
		AssertSessionMissingInput("password").
		AssertGuest()
}

func TestLoginRequiresEmailAndPassword(t *testing.T) {
	client := tests.New(t)

	client.From("/login").Post("/login", url.Values{"email": {"not-an-email"}}).
		AssertInvalid("email", "password").
		AssertGuest()
}

func TestLoginIsThrottledAfterFiveFailures(t *testing.T) {
	client := tests.New(t)
	user := createUserWithPassword(t, client)

	for range 5 {
		client.From("/login").Post("/login", credentials(user.Email, "wrong-password-123")).AssertInvalid("email")
	}

	client.From("/login").Post("/login", credentials(user.Email, testPassword)).
		AssertInvalid("email").
		AssertInvalidMessage("email", "Too many login attempts").
		AssertGuest()

	// The key is email + IP: the same account from another address is not blocked.
	client.NewBrowser().WithIP("203.0.113.7").Post("/login", credentials(user.Email, testPassword)).
		AssertAuthenticatedAs(&user)
}

func TestAuthenticatedUserIsRedirectedAwayFromLogin(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)

	client.ActingAs(&user).WithoutRedirects().Get("/login").AssertRedirect("/")
}

func TestLogout(t *testing.T) {
	client := tests.New(t)
	user := createUserWithPassword(t, client)
	client.Post("/login", credentials(user.Email, testPassword)).AssertAuthenticatedAs(&user)

	client.Post("/logout", nil).
		AssertRedirect("/login").
		AssertGuest().
		AssertInertia("Auth/Login").
		AssertFlash("success", "You have been logged out.")

	client.Get("/").AssertRedirect("/login")
}

func TestLogoutRequiresAuthentication(t *testing.T) {
	client := tests.New(t)

	client.Post("/logout", nil).AssertRedirect("/login")
}

func TestSecurityHeaders(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"APP_URL": "http://localhost"}))

	client.Get("/login").
		AssertOK().
		AssertHeaderContains("Content-Security-Policy", "frame-ancestors 'none'").
		AssertHeaderContains("Content-Security-Policy", "https://cdn.plaid.com").
		AssertHeaderContains("Content-Security-Policy", "connect-src 'self' https://*.plaid.com").
		AssertHeader("X-Content-Type-Options", "nosniff").
		AssertHeader("X-Frame-Options", "DENY").
		AssertHeader("Referrer-Policy", "strict-origin-when-cross-origin").
		AssertHeaderContains("Permissions-Policy", "camera=()").
		AssertHeaderMissing("Strict-Transport-Security")
}

func TestContentSecurityPolicyNonceChangesPerRequest(t *testing.T) {
	client := tests.New(t)

	first := client.Get("/login").Header.Get("Content-Security-Policy")
	second := client.Get("/login").Header.Get("Content-Security-Policy")

	if !strings.Contains(first, "'nonce-") {
		t.Fatalf("Content-Security-Policy %q has no nonce", first)
	}
	if first == second {
		t.Fatalf("two requests got the same Content-Security-Policy nonce: %q", first)
	}
}

func TestStrictTransportSecurityWhenAppURLIsHTTPS(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"APP_URL": "https://finance.example.test"}))

	client.Get("/login").AssertHeaderContains("Strict-Transport-Security", "max-age=31536000")
}

func TestPostWithoutCSRFTokenIsRejected(t *testing.T) {
	client := tests.New(t)
	user := createUserWithPassword(t, client)

	// The test client sends Sec-Fetch-Site: same-origin by default, which
	// passes CSRF protection without a token. A cross-site browser request
	// with no session cookie and no token must be refused.
	request := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(credentials(user.Email, testPassword).Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.Header.Set("Sec-Fetch-Site", "cross-site")

	client.Do(request).
		AssertForbidden().
		AssertHeader("X-CSRF-Error", "token-mismatch").
		AssertGuest()

	client.Get("/").AssertRedirect("/login")
}

func TestSessionRegeneratedOnLogin(t *testing.T) {
	client := tests.New(t)
	user := createUserWithPassword(t, client)
	cookie := config.From(client.Context()).Session.Cookie

	before := client.Get("/login").Cookie(cookie)
	after := client.WithoutRedirects().Post("/login", credentials(user.Email, testPassword)).Cookie(cookie)

	if before == nil || after == nil {
		t.Fatalf("session cookie %q missing: before=%v after=%v", cookie, before, after)
	}
	if before.Value == after.Value {
		t.Fatalf("session ID was not regenerated on login: %q", after.Value)
	}
}

func TestUserIDsAreUUIDs(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)

	id := client.ActingAs(&user).Get("/").AssertOK().Prop[string]("auth.user.id")

	parsed, err := uuid.Parse(id)
	if err != nil {
		t.Fatalf("auth.user.id %q is not a UUID: %v", id, err)
	}
	if version := parsed[6] >> 4; version != 7 {
		t.Fatalf("auth.user.id %q is UUID version %d, want 7", id, version)
	}
}

func TestDashboardDoesNotExposeSecrets(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)

	client.ActingAs(&user).Get("/").
		AssertInertia("Dashboard").
		AssertPropMissing("auth.user.password").
		AssertPropMissing("auth.user.remember_token")
}
