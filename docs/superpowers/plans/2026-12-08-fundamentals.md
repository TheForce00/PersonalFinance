# PersonalFinance Fundamentals (Setup, Auth, Plaid) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Stand up the PersonalFinance repo and Laravel Go web app with real logins, invitations, and a complete Plaid pipeline (link → store → sync 730 days → webhooks/schedule), verified end to end against Plaid Sandbox.

**Architecture:** Modular monolith: one Laravel Go app at `apps/web` run as web, queue worker and scheduler processes. Domain packages (`plaid`, `banksync`, `categories`) hold the logic; handlers, jobs and commands are thin callers. All data is scoped to a **user group** (tenant). UI is deliberately minimal (login, group members, accounts, transactions list); flow/visual design happens in a later session.

**Tech Stack:** Go ≥ 1.27, Laravel Go 0.x (beta) with Inertia + React + TypeScript + Tailwind + Vite Plus, SQLite (`go.laravel.com/db/sqlite`), Plaid REST API via Laravel `httpclient`, `react-plaid-link`, `github.com/golang-jwt/jwt/v5` (webhook JWT verification), GitHub Actions.

**Spec:** `docs/superpowers/specs/2026-12-08-finance-app-design.md` (read it first). Laravel Go docs: https://laravel.com/go/docs (pages at `https://laravel.com/go/docs/0.x/<page>.md`). Laravel Go is beta: when a documented signature differs from the installed version, follow the installed version and the generated starter code, and note the difference in the task report.

**Out of scope for this plan (later plans):** category tree management UI, rules, splits, multi-month payments, budgets, reports, savings goals, dashboard design.

## Global Constraints

- Repo: `~/projects/finance/PersonalFinance/` = git repo `TheForce00/PersonalFinance`, **public**, **no license file**; README says "All rights reserved — license to be decided."
- Parent `~/projects/finance/` (owner's `README.md`, `.env.tmp`) is never inside git.
- App lives at `apps/web`, created with `laravel new web --go`; Go module name `app`.
- Database: `DATABASE_URL=sqlite:storage/database.sqlite`; no SQLite-only SQL (Postgres swap later must be driver + URL only).
- Plaid env vars: `PLAID_ENV` (`sandbox` | `production`, default `sandbox`), `PLAID_CLIENT_ID`, `PLAID_SANDBOX_SECRET`, `PLAID_PRODUCTION_SECRET`, `PLAID_WEBHOOK_URL` (optional). Empty fallbacks in `services.New`; fail at call time.
- Plaid hosts: `https://sandbox.plaid.com`, `https://production.plaid.com`.
- Link token: `products: ["transactions"]`, `transactions.days_requested: 730`, `country_codes: ["US"]`, `language: "en"`, `client_name: "PersonalFinance"`, `user.client_user_id` = app user ID as decimal string, **no** `redirect_uri`; update mode = `access_token` set and **no** `products`.
- `/transactions/sync` `count: 500`.
- Trial cap: **10** production items ever, removed ones included.
- All development and tests use **Sandbox**; tests never make real HTTP calls (`PreventStrayRequests()`).
- Access tokens: `crypt.Encrypted[string]`, `json:"-"`, never logged, never in Inertia props or JSON responses.
- Money: `numeric.Decimal`; Plaid sign kept (positive = money out).
- Conventions: generators (`laravel make:migration`, `make:job`, `make:command`); handlers `func(r *web.Request) *web.Response` in `handlers/<resource>/`; form structs with `Rules()` + `r.Validate[T]()`; `date.Now(ctx)` not `time.Now()`; `slog.*Context`; no bare goroutines; services concurrency-safe; forward-only migrations.
- Never commit `.env`, `.env.tmp`, `*.sqlite`, or real financial data. Test fixtures are invented.
- **Primary keys: UUIDv7** (`uuid.UUID` model IDs generated on create; `table.UUID("id").Primary()`-style per the Schema docs; FKs via `ForeignUUID`) for every app table including `users`. Framework-owned tables (queue, sessions, cache) unchanged. All Go signatures below that pass record IDs use `uuid.UUID`.
- **Security baseline** (spec section "Security baseline") applies to every task.
- Tenancy: every data table has `user_group_id`; every handler/job/command query is scoped to the current (or the item's) user group. Table names `user_groups`, `user_group_members` (avoid bare `groups`: reserved word in MySQL 8).

## Review Focus

1. **Plaid amounts as JSON numbers** (e.g. `1234.56`, `0.1`) must land in the DB exactly, never via `float64` rounding → Task 4 test `TestDecodesAmountsExactly`.
2. **Pending→posted pair inside one sync batch in either page order** must keep a manual category/notes on the posted row → Task 7 test `TestPendingToPostedCarriesManualCategoryAcrossPages`.
3. **Same item synced concurrently** (webhook + schedule + "Sync now") must not interleave or lose the cursor; the second run waits/releases → Task 7 test `TestConcurrentSyncIsRejected`.
4. **Same institution linked twice / same `item_id` exchanged twice** must not duplicate items or accounts and must warn before spending a slot → Task 6 tests `TestExchangeIsIdempotentOnItemID`, `TestLinkTokenWarnsWhenInstitutionAlreadyLinked`.
5. **A user from another user group guessing IDs** (`/plaid/items/7/sync`, `/accounts/3/hidden`) must get 404 and change nothing → Task 6 test `TestOtherGroupCannotTouchItemsOrAccounts`, Task 9 test `TestTransactionsScopedToGroup`.
6. **Missing or wrong Plaid keys** must show a clear error on the Accounts page, not a 500 or a panic → Task 4 `TestNotConfigured`, Task 6 `TestLinkTokenWithoutKeysShowsError`.

---

### Task 1: Toolchain, repository, app scaffold, CI

**Files:**
- Create: `PersonalFinance/README.md`, `PersonalFinance/REGISTRY.md`, `PersonalFinance/.gitignore`, `PersonalFinance/.github/workflows/web.yml`
- Move: `~/projects/finance/docs/` → `PersonalFinance/docs/`
- Create (generator): `PersonalFinance/apps/web/**` via `laravel new web --go`
- Modify: `apps/web/bootstrap/app.go` (SQLite driver), `apps/web/.env`, create `apps/web/.env.example`
- Modify: `~/projects/finance/.env.tmp` (emptied, file kept)

- [ ] **Step 1: Install toolchain**

Run: `brew install go node git` then `curl -fsSL https://laravel.com/install.sh | sh`, open a new shell.
Expected: `go version` ≥ `go1.27`; `node --version` is an LTS; `laravel --version` prints "Laravel CLI". If Homebrew's Go is < 1.27, install from https://go.dev/dl/ instead.

- [ ] **Step 2: Create repo folder and move docs**

```bash
mkdir -p ~/projects/finance/PersonalFinance/apps
mv ~/projects/finance/docs ~/projects/finance/PersonalFinance/docs
cd ~/projects/finance/PersonalFinance && git init -b main
```

- [ ] **Step 3: Write `.gitignore` before anything else is added**

Must ignore: `.env`, `.env.*` except `!.env.example`, `*.sqlite`, `*.sqlite-*`, `node_modules/`, `.DS_Store`, build output (`apps/web/app` binary, `apps/web/public/build/`). Keep the starter's own `apps/web/.gitignore` too.

- [ ] **Step 4: Scaffold the app**

Run: `cd apps && laravel new web --go` (answer prompts with defaults; no starter auth kit if offered).
Expected: `apps/web/go.mod` has `module app`; `apps/web/bootstrap/app.go`, `routes/web.go`, `tests/tests.go` exist.

- [ ] **Step 5: Switch to SQLite**

In `bootstrap/app.go` replace `postgres.Driver` with `sqlite.Driver` (import `go.laravel.com/db/sqlite`), `go mod tidy`; set `DATABASE_URL=sqlite:storage/database.sqlite` in `.env`.
Run: `laravel migrate && go test ./...`
Expected: migrations run; all starter tests PASS (tests use in-memory SQLite).

- [ ] **Step 6: Move Plaid keys without printing them**

Write a throwaway script (not committed, not echoing values) that reads `~/projects/finance/.env.tmp` lines `PLAID_Client-id`, `plaid sandbox key`, `plaid prod key` and appends to `apps/web/.env`: `PLAID_ENV=sandbox`, `PLAID_CLIENT_ID=…`, `PLAID_SANDBOX_SECRET=…`, `PLAID_PRODUCTION_SECRET=…`, `PLAID_WEBHOOK_URL=`. Then overwrite `.env.tmp` with only its first comment line plus `# Keys moved to PersonalFinance/apps/web/.env on 2026-12-08`.
Create `apps/web/.env.example` from the starter's example (if any) plus those five names with empty values.
Verify: `grep -c PLAID_ apps/web/.env` → 5; `.env.tmp` contains no `=`; `git status --ignored` lists `.env` as ignored.

- [ ] **Step 7: README and REGISTRY**

`README.md`: what the app is (one paragraph from the spec's Intent), stack, how to run (`laravel dev`, `laravel schedule:work`, `laravel user:create`), Sandbox-first warning about the 10-slot Trial cap, links to `docs/`, and "All rights reserved — license to be decided." No license file.
`REGISTRY.md`: table `Name | Used for | License | Source`. Rows: Laravel Go (confirm license from the `laravel` GitHub org repo's LICENSE file — record what it actually says), Go, React, Inertia, Tailwind, Vite Plus, react-plaid-link, golang-jwt/jwt v5, Plaid API (terms, not a code license). Read each license from its repo/package, don't assume.

- [ ] **Step 8: CI workflow**

`.github/workflows/web.yml`: on push/PR with `paths: ["apps/web/**", ".github/workflows/web.yml"]`; `working-directory: apps/web`; `actions/setup-go` with `go-version-file: apps/web/go.mod`; `actions/setup-node` LTS; `npm ci`; `npm run check`; `npm run build`; `go vet ./...`; `go test ./...`; `go run golang.org/x/vuln/cmd/govulncheck@latest ./...`; `npm audit --audit-level=high`. Separate job: gitleaks secret scan over the whole repo. Add `.github/dependabot.yml` (gomod in `apps/web`, npm in `apps/web`, github-actions in `/`, weekly).

- [ ] **Step 8b: SECURITY.md and repo security settings**

`SECURITY.md`: how to report a vulnerability privately (GitHub private vulnerability reporting), what not to post publicly. After the repo exists (Step 10): `gh api -X PATCH repos/TheForce00/PersonalFinance -f security_and_analysis[secret_scanning][status]=enabled -f security_and_analysis[secret_scanning_push_protection][status]=enabled` and enable private vulnerability reporting; verify with `gh api repos/TheForce00/PersonalFinance --jq .security_and_analysis`.

- [ ] **Step 8c: UUID primary keys from the first migration**

Before the first real `laravel migrate`, change the starter `users` migration and `models.User` to a UUID `ID` (per the Models/Schema docs); update the starter user factory. Run `laravel migrate:fresh && go test ./...` → PASS. If the installed auth package cannot work with UUID user IDs, stop and report (fallback decision belongs to the owner).

- [ ] **Step 9: Verify app boots**

Run: `cd apps/web && laravel dev` (background), then `curl -s -o /dev/null -w '%{http_code}' http://127.0.0.1:8000/up`
Expected: `200`. Stop the server.

- [ ] **Step 10: Commit and publish**

```bash
git add -A && git status   # confirm no .env, .sqlite, .env.tmp
git commit -m "chore: scaffold PersonalFinance with Laravel Go web app"
gh auth status             # must show account TheForce00; stop and ask if not
gh repo create TheForce00/PersonalFinance --public --source . --push
```
Expected: repo exists publicly; CI run for `web.yml` goes green (`gh run watch` not used; check `gh run list`).

---

### Task 2: Login, logout, `user:create`

**Files:**
- Create: `apps/web/handlers/sessions/sessions.go` (login form, login, logout), `apps/web/handlers/dashboard/dashboard.go`, `apps/web/commands/create_user.go` (via `laravel make:command user:create`)
- Create: migrations `create_user_groups_table`, `create_user_group_members_table` (via `laravel make:migration`), `apps/web/models/user_group.go`, `apps/web/models/user_group_member.go`, `apps/web/groups/groups.go`
- Create: `apps/web/resources/js/pages/Auth/Login.tsx`, `apps/web/resources/js/pages/Dashboard.tsx`
- Modify: `apps/web/routes/web.go`, `apps/web/bootstrap/app.go` (ensure `auth.Session[models.User]{}` in web middleware; app password rule)
- Test: `apps/web/tests/feature/sessions_test.go`, `apps/web/tests/feature/create_user_test.go`

**Interfaces:**
- Produces: route names `login` (GET/POST `/login`), `logout` (POST `/logout`), `dashboard` (GET `/`); an authenticated route group (`auth.Authenticate{}`) that later tasks add routes to; `models.CurrentUser(ctx) *models.User` helper in `models/user.go`.
- Produces: tables `user_groups` (`id`, `name`, timestamps) and `user_group_members` (`id`, `user_group_id` FK, `user_id` FK unique, `role` string `owner|member`, timestamps) via `laravel make:migration`; models `models.UserGroup`, `models.UserGroupMember`; `models.CurrentGroupID(ctx) (uuid.UUID, error)` (member row of the current user; error if none); `groups.CreateForUser(ctx, user *models.User, name string) (models.UserGroup, error)` in package `groups` (creates group + owner membership).
- Produces: `factories.User` (starter's, or create in `database/factories/user.go`).

- [ ] **Step 1: Write failing tests** (`sessions_test.go`)

```go
func TestGuestIsRedirectedToLogin(t *testing.T)        // client.Get("/").AssertRedirect("/login")
func TestLoginPageRenders(t *testing.T)                // client.Get("/login").AssertOK().AssertInertia("Auth/Login")
func TestLoginWithValidCredentials(t *testing.T)       // user with password "correct-horse-battery"; Post("/login", email,password) → AssertRedirect("/"); then Get("/") AssertInertia("Dashboard")
func TestLoginWithWrongPassword(t *testing.T)          // AssertRedirectBackWithErrors / AssertInvalid("email")
func TestLoginIsThrottledAfterFiveFailures(t *testing.T) // 5 bad posts, 6th with correct password → still AssertInvalid("email")
func TestAuthenticatedUserIsRedirectedAwayFromLogin(t *testing.T) // ActingAs(user).Get("/login").AssertRedirect("/")
func TestLogout(t *testing.T)                          // ActingAs(user).Post("/logout") → AssertRedirect("/login"); Get("/") → redirect /login
```

```go
func TestSecurityHeaders(t *testing.T)        // Get("/login") → headers Content-Security-Policy contains "frame-ancestors 'none'" and "cdn.plaid.com"; X-Content-Type-Options "nosniff"; Referrer-Policy "strict-origin-when-cross-origin"
func TestPostWithoutCSRFTokenIsRejected(t *testing.T) // raw POST /login without the CSRF token/cookie (bypass the test client's automatic token if it adds one) → 419/403, not logged in
func TestSessionRegeneratedOnLogin(t *testing.T)      // session id cookie before login != after
func TestUserIDsAreUUIDs(t *testing.T)                // created user ID parses as UUID version 7
```

- [ ] **Step 2: Run** `go test ./tests/feature -run 'Login|Logout|Guest|Security|CSRF|Session|UUID' -v` → FAIL (routes missing).

- [ ] **Step 3: Implement** `sessions.Create`, `sessions.Store`, `sessions.Destroy`, `dashboard.Show` as `func(r *web.Request) *web.Response`. `Store` validates a `LoginForm{Email, Password, Remember bool}` (`rule.Required`, `rule.Email`), throttles with `rate.Check/Hit/Clear` keyed by lowercase email + IP at `rate.PerMinute(5)`, calls `auth.Attempt`, then `auth.RedirectIntendedRoute("dashboard")`. `Destroy` calls `auth.Logout` and redirects to `login`. Wrap dashboard in `auth.Authenticate{}`, login routes in `auth.RedirectIfAuthenticated{}`. `Login.tsx` uses `<Form>` from `@inertiajs/react` showing `errors.email`. `Dashboard.tsx`: heading "PersonalFinance" + user name + logout button (design later). Add `securityheaders.Middleware` (package `securityheaders`, appended to web middleware in `bootstrap/app.go`) setting the headers from the spec's Security baseline; HSTS only when `APP_URL` is https. Confirm the framework's CSRF and session-regeneration behavior; add only what is missing.

- [ ] **Step 4: Run** same command → PASS.

- [ ] **Step 5: Failing tests for `user:create`** (`create_user_test.go`)

```go
func TestCreateUserCommand(t *testing.T)            // client.Command("user:create --name=Owner --email=owner@example.test --password=correct-horse-battery").AssertSuccessful(); AssertDatabaseHas("users", {"email":"owner@example.test"}); password column != plaintext; Post /login with it succeeds; AssertDatabaseHas("user_groups", {"name":"Owner's group"}); member row role "owner"
func TestCreateUserRejectsDuplicateEmail(t *testing.T) // second run same email → non-zero exit, error output contains "already"
func TestCreateUserPromptsWhenFlagsMissing(t *testing.T) // laraveltest.Answer for name/email/secret password prompts → user created
```

- [ ] **Step 6: Implement** `CreateUser` command (`Name() "user:create"`, flags `--name --email --password`, prompts with `c.Ask`/`c.Secret` when missing, validate email + password rule `rule.Password.Min(12)`, hash per the Hashing docs page; create user and `groups.CreateForUser(ctx, &user, name+"'s group")` in one `db.Transaction`). Run tests → PASS.

- [ ] **Step 7: Commit** `git commit -m "feat(web): login, logout and user:create command"`

---

### Task 3: Invitations and group members page

**Files:**
- Create: migration `create_invitations_table` (via `laravel make:migration`), `apps/web/models/invitation.go`, `apps/web/handlers/members/members.go`, `apps/web/handlers/invitations/invitations.go`
- Create: `resources/js/pages/Members/Index.tsx`, `resources/js/pages/Invitations/Accept.tsx`, `resources/js/pages/Invitations/Invalid.tsx`
- Modify: `routes/web.go`
- Test: `tests/feature/invitations_test.go`

**Interfaces:**
- Consumes: authenticated route group, `models.CurrentUser`.
- Produces: table `invitations` (`id`, `user_group_id` FK, `invited_by_id` FK users, `email` string, `token_hash` string unique, `expires_at` timestamp, `accepted_at` timestamp nullable, timestamps); routes `members` GET `/members`, POST `/invitations`, DELETE `/invitations/{invitation}`, GET/POST `/invitations/accept/{token}` (guest-accessible).

- [ ] **Step 1: Failing tests**

```go
func TestMembersListsGroupUsersAndPendingInvitations(t *testing.T) // AssertInertia("Members/Index"), AssertProp("members.0.email", owner.Email), role "owner"; users of another group not listed; props must not contain "token_hash"
func TestCreateInvitationShowsLinkOnce(t *testing.T)            // Post("/invitations", email=spouse@example.test) → redirect; session flash "invite_url" starts with APP_URL+"/invitations/accept/"; DB row token_hash != token in URL
func TestCreateInvitationRequiresAuth(t *testing.T)             // guest Post → redirect /login
func TestCreateInvitationRejectsExistingUserEmail(t *testing.T) // AssertInvalid("email")
func TestAcceptValidInvitation(t *testing.T)                    // Get accept URL → AssertInertia("Invitations/Accept") with prop email; Post name+password+password_confirmation → user created with invite email, member of the inviter's group with role "member", accepted_at set, logged in, redirect "/"
func TestOnlyOwnersCanInviteOrRevoke(t *testing.T)              // member Post /invitations → 403
func TestAcceptExpiredInvitation(t *testing.T)                  // client.Travel(8*24h) → Get → AssertInertia("Invitations/Invalid")
func TestInvitationCannotBeReused(t *testing.T)                 // accept, logout, Get same URL → Invalid
func TestTamperedTokenIsInvalid(t *testing.T)                   // change one char → Invalid
func TestInvitationTokenEntropy(t *testing.T)                   // token decodes to 32 bytes; two invites → different tokens
func TestRevokeInvitation(t *testing.T)                         // Delete → row gone; old URL → Invalid
```

- [ ] **Step 2: Run** `go test ./tests/feature -run Invitation -v` → FAIL.

- [ ] **Step 3: Implement.** Token = 32 bytes `crypto/rand`, base64url (no padding); store `hex(sha256(token))`; lookup by hash. Expiry = `date.Now(ctx)` + 7 days. Flash the full URL once (`inertia.Flash(r, "invite_url", url)`); Members page shows it with a copy button. Accept form: `name` required max 255, `password` `rule.Password.Min(12)` + `Confirmed`. Accept creates user + `member` row in the invitation's group + marks accepted in one `db.Transaction`, then `auth.Login`. Revoke only finds invitations of the current group.

- [ ] **Step 4: Run** tests → PASS. Run full `go test ./...` → PASS.

- [ ] **Step 5: Commit** `git commit -m "feat(web): user group invitations and members page"`

---

### Task 4: Plaid client package and service wiring

**Files:**
- Create: `apps/web/plaid/client.go` (Client, Config, base URL/secret selection, `post` helper), `plaid/errors.go`, `plaid/link.go`, `plaid/items.go`, `plaid/accounts.go`, `plaid/transactions.go`, `plaid/webhooks.go`
- Modify: `apps/web/services/services.go` (add `Plaid *plaid.Client`)
- Test: `apps/web/tests/feature/plaid_client_test.go`

**Interfaces:**
- Produces:

```go
type Config struct{ Env, ClientID, SandboxSecret, ProductionSecret, WebhookURL string }
func NewClient(cfg Config) *Client
func (c *Client) Env() string                                          // "sandbox" | "production"
var ErrNotConfigured = errors.New("plaid: client id or secret not set")
type Error struct{ Status int; Type, Code, Message, RequestID string } // implements error; never includes tokens
func IsCode(err error, code string) bool

type LinkTokenRequest struct{ UserID string; AccessToken string } // AccessToken set => update mode
func (c *Client) CreateLinkToken(ctx context.Context, req LinkTokenRequest) (string, error)
type Exchange struct{ AccessToken, ItemID string }
func (c *Client) ExchangePublicToken(ctx context.Context, publicToken string) (Exchange, error)
type Item struct{ ItemID, InstitutionID, InstitutionName string; Error *Error }
func (c *Client) GetItem(ctx context.Context, accessToken string) (Item, error)
type Account struct{ AccountID, Name, OfficialName, Mask, Type, Subtype, ISOCurrencyCode string; Current, Available, Limit *numeric.Decimal }
func (c *Client) GetAccounts(ctx context.Context, accessToken string) ([]Account, error)
type Transaction struct{ TransactionID, AccountID, PendingTransactionID, Name, MerchantName, ISOCurrencyCode, Date, AuthorizedDate string; Amount numeric.Decimal; Pending bool; Category PFC; Raw json.RawMessage }
type PFC struct{ Primary, Detailed, ConfidenceLevel string }
type RemovedTransaction struct{ TransactionID, AccountID string }
type SyncPage struct{ Added, Modified []Transaction; Removed []RemovedTransaction; Accounts []Account; NextCursor string; HasMore bool; UpdateStatus string }
func (c *Client) SyncTransactions(ctx context.Context, accessToken, cursor string) (SyncPage, error) // count 500
func (c *Client) RemoveItem(ctx context.Context, accessToken string) error
func (c *Client) WebhookVerificationKey(ctx context.Context, keyID string) (ecdsa.PublicKey, int64 /*expired_at unix or 0*/, error)
```
- `services.From(ctx).Plaid` returns the client, built in `services.New` from env with empty fallbacks.

- [ ] **Step 1: Failing tests** (use `httpclienttest.New(...)` with `.PreventStrayRequests()`; check the installed signature of `httpclienttest.New`)

```go
func TestCreateLinkTokenRequestBody(t *testing.T) // AssertSent: URL https://sandbox.plaid.com/link/token/create; headers PLAID-CLIENT-ID, PLAID-SECRET == sandbox secret; JSON has products ["transactions"], transactions.days_requested 730, country_codes ["US"], language "en", client_name "PersonalFinance", user.client_user_id "42", no "redirect_uri", no "webhook" when WebhookURL empty
func TestCreateLinkTokenIncludesWebhookWhenSet(t *testing.T)
func TestUpdateModeLinkTokenHasNoProducts(t *testing.T) // AccessToken set → body has access_token, no "products", no "transactions"
func TestProductionUsesProductionHostAndSecret(t *testing.T)
func TestDecodesPlaidError(t *testing.T)   // 400 {"error_type":"ITEM_ERROR","error_code":"ITEM_LOGIN_REQUIRED",...} → IsCode(err,"ITEM_LOGIN_REQUIRED"); err.Error() contains no access token
func TestNotConfigured(t *testing.T)       // empty ClientID → errors.Is(err, ErrNotConfigured); no request sent (AssertNothingSent)
func TestSyncTransactionsDecodesPage(t *testing.T) // fixture with added/modified/removed/accounts/has_more/next_cursor/transactions_update_status; body has count 500 and cursor omitted when ""
func TestDecodesAmountsExactly(t *testing.T) // amounts 1234.56, 0.1, -25 in JSON → Decimal strings "1234.56", "0.1", "-25"
```

- [ ] **Step 2: Run** `go test ./tests/feature -run Plaid -v` → FAIL.

- [ ] **Step 3: Implement.** One unexported `post(ctx, path string, body any, out any) error` using `httpclient.JSON(body).Header(...).Timeout(30*time.Second).Retry(2, 500*time.Millisecond)` (retry only connection errors/429/5xx), decoding non-2xx into `*Error`. Decode amounts through `json.Decoder.UseNumber()` (or `numeric.Decimal`'s own JSON unmarshal if it accepts numbers exactly — verify) so no float64 path exists. Keep `Raw` per transaction. Fixtures invented, shaped like Plaid's documented responses.

- [ ] **Step 4: Run** → PASS; `go vet ./...` clean.

- [ ] **Step 5: Commit** `git commit -m "feat(web): Plaid API client over Laravel httpclient"`

---

### Task 5: Core finance schema and models

**Files:**
- Create (via `laravel make:migration`): `create_plaid_items_table`, `create_accounts_table`, `create_categories_table`, `create_transactions_table`
- Create: `models/plaid_item.go`, `models/account.go`, `models/category.go`, `models/transaction.go`, `database/factories/plaid_item.go`, `account.go`, `transaction.go`
- Test: `tests/feature/models_test.go`

**Interfaces:**
- Produces tables exactly as the spec's Data model section for `plaid_items`, `accounts`, `categories`, `transactions` — each with `user_group_id` FK (indexed) — **minus** columns owned by later plans (`transactions.category_rule_id`, `transactions.period_months`; `categories.position` may be included now). Unique: `plaid_items.item_id`, `accounts.plaid_account_id`, `transactions.plaid_transaction_id`, `categories(user_group_id, plaid_detailed)`. Indexes: `transactions(account_id, date)`, `transactions(date)`.
- Model structs `models.PlaidItem` (field `AccessToken crypt.Encrypted[string] \`json:"-"\``), `models.Account`, `models.Category`, `models.Transaction`; status constants `models.ItemActive|ItemLoginRequired|ItemError|ItemRemoved`, `models.CategorySourcePlaid|CategorySourceManual`, kinds `models.KindExpense|KindIncome|KindTransfer`.
- Money columns `table.Decimal(name, 14, 2)`; `raw` as `JSON`.

- [ ] **Step 1: Failing tests**

```go
func TestAccessTokenIsEncryptedAtRest(t *testing.T) // create item with token "access-sandbox-123"; raw column via db.Table("plaid_items").Value[string] != "access-sandbox-123"; model.Find → AccessToken.Value == "access-sandbox-123"
func TestAccessTokenNotSerialized(t *testing.T)     // json.Marshal(item) does not contain "access-sandbox"
func TestTransactionAmountRoundTrip(t *testing.T)    // 1234.56 and -0.10 stored and read back equal
func TestUniquePlaidIDs(t *testing.T)               // duplicate plaid_transaction_id insert → error
```

- [ ] **Step 2: Run** → FAIL. **Step 3:** write migrations (add to `migrations.All` by generator), models, factories. **Step 4:** `laravel migrate:fresh && go test ./...` → PASS.

- [ ] **Step 5: Commit** `git commit -m "feat(web): plaid items, accounts, categories, transactions schema"`

---

### Task 6: Link flow, Accounts page, slot guard, reconnect, remove

**Files:**
- Create: `handlers/plaiditems/plaiditems.go` (link token, store, reconnect token, reconnected, sync now, destroy), `handlers/accounts/accounts.go` (index, hide toggle), `banksync/slots.go` (Trial slot count)
- Create: `resources/js/pages/Accounts/Index.tsx`, `resources/js/components/PlaidLinkButton.tsx`
- Modify: `routes/web.go`, `package.json` (add `react-plaid-link`)
- Test: `tests/feature/plaid_link_test.go`

**Interfaces:**
- Consumes: `plaid.Client` (Task 4), models (Task 5), `jobs.SyncItem` (Task 7 — create the job file stub with `laravel make:job SyncItem` here if Task 7 isn't done; its `Handle` is filled in Task 7).
- Produces: `banksync.SlotsUsed(ctx) (int, error)` = count of **all** `plaid_items` with `environment = "production"` (all statuses, all groups — the Trial cap is per Plaid account, not per group); `banksync.TrialLimit = 10`. Item/account route params are loaded scoped to the current group (404 otherwise).
- Routes (auth group): GET `/accounts` (`accounts`), POST `/plaid/link-token` → JSON `{"link_token": "..."}`, POST `/plaid/items` (body `public_token`, `institution_id`, `institution_name`), POST `/plaid/items/{item}/link-token` (update mode JSON), POST `/plaid/items/{item}/reconnected`, POST `/plaid/items/{item}/sync`, DELETE `/plaid/items/{item}`, PATCH `/accounts/{account}/hidden`.

- [ ] **Step 1: Failing tests**

```go
func TestAccountsPageShowsItemsAndSlots(t *testing.T)   // AssertInertia("Accounts/Index"); AssertProp("slots.used", 0); AssertProp("slots.limit", 10); AssertProp("plaid_env","sandbox"); body AssertDontSee("access-sandbox")
func TestLinkTokenEndpoint(t *testing.T)                // fake /link/token/create → PostJSON → AssertJSONPath("link_token","link-sandbox-abc"); sent client_user_id == strconv of acting user ID
func TestLinkTokenBlockedWhenProductionSlotsExhausted(t *testing.T) // PLAID_ENV=production env option, 10 production items (some status removed) → 422, nothing sent to Plaid
func TestLinkTokenWarnsWhenInstitutionAlreadyLinked(t *testing.T) // Accounts page prop "linked_institution_ids" contains existing institution; front end confirms before linking (prop presence is the tested contract)
func TestLinkTokenWithoutKeysShowsError(t *testing.T)   // empty PLAID_CLIENT_ID → 503 JSON {"message": contains "Plaid is not configured"}
func TestStoreExchangesAndSavesItem(t *testing.T)       // fakes exchange, item/get, accounts/get; queuetest fake; Post → redirect accounts; AssertDatabaseHas plaid_items{item_id, environment:"sandbox", status:"active"}; accounts rows; queue AssertPushed SyncItem with PlaidItemID
func TestExchangeIsIdempotentOnItemID(t *testing.T)     // exchange returns same item_id twice → 1 item row, accounts not duplicated
func TestReconnectUsesUpdateMode(t *testing.T)          // item status login_required → POST /plaid/items/{id}/link-token sends access_token, no products; /reconnected sets status active and pushes SyncItem
func TestSyncNowDispatchesJob(t *testing.T)
func TestRemoveItemCallsPlaidAndKeepsRow(t *testing.T)  // DELETE → /item/remove sent; status "removed"; still counted by SlotsUsed when production
func TestOtherUsersCannotSeeAccessTokens(t *testing.T)  // any JSON/Inertia response for second user → AssertDontSee token
func TestHideAccount(t *testing.T)
func TestOtherGroupCannotTouchItemsOrAccounts(t *testing.T) // user B (other group) → sync/reconnect/remove/hide on A's IDs → 404; Accounts page shows none of A's items
func TestMalformedIDIs404(t *testing.T)                     // /plaid/items/not-a-uuid/sync → 404, not 500
```

- [ ] **Step 2: Run** `go test ./tests/feature -run 'Link|Store|Reconnect|Sync|Remove|Accounts|Hide' -v` → FAIL.

- [ ] **Step 3: Implement handlers.** Store: validate form, exchange, upsert `plaid_items` on `item_id` (re-encrypt token), `GetItem` + `GetAccounts`, upsert accounts on `plaid_account_id` with `user_id` = current user, `source` "plaid", then `queue.Dispatch(r, jobs.SyncItem{PlaidItemID: id})`, flash "Linked {institution}. Importing up to 2 years of history — this can take a while." Plaid errors → flash error, redirect back; never a 500.

- [ ] **Step 4: Implement front end.** `PlaidLinkButton` (`usePlaidLink`): fetch link token on click; in production show a confirm dialog "This permanently uses 1 of your 10 Plaid Trial connections ({used} used). Continue?"; if `onSuccess` metadata institution is already linked, the confirm before exchanging says so. On success POST `/plaid/items` via Inertia router. Accounts page: per item → institution, status badge, last sync, update status, buttons Sync now / Reconnect (when `login_required`) / Remove (confirm text says the slot is not freed); per account → name, mask, type, balances, hide toggle; header shows env badge and "Trial slots: used/10" (production only).

- [ ] **Step 5: Run** tests → PASS; `npm run check && npm run build` → success.

- [ ] **Step 6: Commit** `git commit -m "feat(web): Plaid Link flow, accounts page, trial slot guard"`

---

### Task 7: Sync engine and `SyncItem` job

**Files:**
- Create: `apps/web/banksync/sync.go` (orchestration), `banksync/apply.go` (DB writes), `banksync/lock.go`, `apps/web/categories/plaid.go` (first-sight categories)
- Modify: `apps/web/jobs/sync_item.go` (from Task 6 stub), `jobs/jobs.go` (generator registers it)
- Test: `tests/feature/sync_test.go`, `categories/plaid_test.go` (plain unit test for naming/kind)

**Interfaces:**
- Consumes: `plaid.Client.SyncTransactions`, models.
- Produces:

```go
type Result struct{ Added, Modified, Removed int; UpdateStatus string; Complete bool }
var ErrSyncInProgress = errors.New("banksync: item is already syncing")
func SyncItem(ctx context.Context, plaidItemID uuid.UUID) (Result, error)
// categories
func EnsurePlaidCategory(ctx context.Context, userGroupID uuid.UUID, primary, detailed string) (uuid.UUID, error) // returns child (detailed) category id in that group, creating parent+child on first sight
func DefaultKind(primary, detailed string) string // TRANSFER_IN, TRANSFER_OUT, LOAN_PAYMENTS_CREDIT_CARD_PAYMENT → transfer; INCOME → income; else expense
func DisplayName(primary, detailed string) (parent, child string) // "FOOD_AND_DRINK","FOOD_AND_DRINK_COFFEE" → "Food and Drink","Coffee"
```
- Job: `jobs.SyncItem{PlaidItemID uuid.UUID}`; `JobOptions`: `Tries: 3`, `Backoff: {30s, 2m}`, `Timeout: 5m`.

**Algorithm (not determined by signatures):**

```
lock item (cache lock key "banksync:item:{id}", TTL 10m; held → ErrSyncInProgress)
item := load; skip unless status active and environment == plaid.Env()
start := item.sync_cursor
loop:
  pages = []; cursor = start
  repeat: page = SyncTransactions(cursor); pages += page; cursor = page.NextCursor; until !page.HasMore
  on IsCode(err,"TRANSACTIONS_SYNC_MUTATION_DURING_PAGINATION"): goto loop (max 3 restarts)
db.Transaction:
  upsert accounts from all pages' Accounts (by plaid_account_id)
  index removed IDs; for each removed pending row with category_source manual, remember {category_id, notes} by its plaid_transaction_id
  upsert added+modified by plaid_transaction_id:
    category: keep existing if row exists with source manual;
              else if pending_transaction_id in remembered manual → use it, source manual, copy notes;
              else EnsurePlaidCategory → source plaid
  delete removed (by plaid_transaction_id)
  save sync_cursor = last NextCursor (only if non-empty), update_status, last_synced_at = date.Now(ctx), last_error = nil
```
Job: `ErrSyncInProgress` → `queue.Release(1*time.Minute)`; `ITEM_LOGIN_REQUIRED` → status `login_required`, `last_error` = code, return nil (no retry); other Plaid error → `last_error`, return err (retry). After success, if `UpdateStatus != "HISTORICAL_UPDATE_COMPLETE"` → dispatch itself with `Delay(5*time.Minute)`.

- [ ] **Step 1: Failing tests** (fake Plaid with `httpclienttest.NewSequence` for multi-page)

```go
func TestSyncInsertsAddedTransactionsAcrossPages(t *testing.T)   // 2 pages (has_more true/false) → 3 rows; cursor saved = page 2 next_cursor
func TestSyncAppliesModifiedAndRemoved(t *testing.T)
func TestSyncRestartsOnMutationDuringPagination(t *testing.T)    // page1 ok, page2 error code → restart from original cursor; final rows correct, no duplicates
func TestManualCategorySurvivesModified(t *testing.T)            // row source manual, Plaid modifies it with new PFC → category_id unchanged
func TestPendingToPostedCarriesManualCategoryAcrossPages(t *testing.T) // pending (manual, notes "gift") removed on page 2, posted with pending_transaction_id added on page 1 → posted row has manual category + notes; also the reverse page order
func TestFirstSightCreatesCategoryTree(t *testing.T)            // FOOD_AND_DRINK/FOOD_AND_DRINK_COFFEE → parent "Food and Drink", child "Coffee" kind expense, child.plaid_detailed set; second sync reuses them
func TestSyncWritesOnlyIntoItemsGroup(t *testing.T)             // items in groups A and B; syncing A's item creates transactions/categories/accounts with A's user_group_id only
func TestTransferCategoriesGetTransferKind(t *testing.T)
func TestLoginRequiredMarksItem(t *testing.T)                    // job run → status login_required, no retry (client.Attempt(job).AssertSucceeded())
func TestIncompleteHistoryRedispatchesWithDelay(t *testing.T)    // update status INITIAL_UPDATE_COMPLETE → queuetest AssertPushed SyncItem delayed 5m
func TestCompleteHistoryDoesNotRedispatch(t *testing.T)
func TestConcurrentSyncIsRejected(t *testing.T)                  // hold lock, call SyncItem → errors.Is(err, ErrSyncInProgress); job releases instead of failing
func TestSandboxItemNotSyncedInProductionMode(t *testing.T)      // PLAID_ENV=production, item environment sandbox → no request sent
func TestAccountsBalancesUpdatedFromSync(t *testing.T)
```
`categories/plaid_test.go`: table tests for `DisplayName` and `DefaultKind` (`LOAN_PAYMENTS_CAR_PAYMENT` → expense, `INCOME_WAGES` → income).

- [ ] **Step 2: Run** `go test ./... -run 'Sync|Category|Pending|Login|History|Concurrent|Sandbox|Balances|DisplayName|DefaultKind' -v` → FAIL.
- [ ] **Step 3: Implement** per the algorithm (cache lock per the Cache docs, taken before the DB transaction).
- [ ] **Step 4: Run** → PASS; full `go test ./...` → PASS.
- [ ] **Step 5: Commit** `git commit -m "feat(web): transactions sync engine and SyncItem job"`

---

### Task 8: Plaid webhooks with signature verification

**Files:**
- Create: `apps/web/handlers/webhooks/plaid.go`, `apps/web/plaid/verify.go`
- Modify: `routes/api.go` (route → `/api/webhooks/plaid`; update the spec/README Funnel note to this path), `go.mod` (`github.com/golang-jwt/jwt/v5`)
- Test: `tests/feature/plaid_webhook_test.go`

**Interfaces:**
- Produces: `func (c *Client) VerifyWebhook(ctx context.Context, header string, body []byte) error` — ES256 JWT from `Plaid-Verification`; `kid` from JWT header → `WebhookVerificationKey` (cache keys in-process by kid, concurrency-safe; refetch on unknown kid); reject alg ≠ ES256, `iat` older than 5 minutes (`date.Now(ctx)`), or `request_body_sha256` ≠ hex SHA-256 of body (constant-time compare). Returns `plaid.ErrInvalidWebhook` on any failure.
- Route POST `/api/webhooks/plaid`, no session, no auth.

- [ ] **Step 1: Failing tests** (generate an ECDSA P-256 key in the test; fake `/webhook_verification_key/get` returning its JWK; sign with golang-jwt)

```go
func TestWebhookRejectsMissingSignature(t *testing.T)   // 401, nothing dispatched
func TestWebhookRejectsBadSignature(t *testing.T)       // signed by another key → 401
func TestWebhookRejectsTamperedBody(t *testing.T)       // body changed after signing → 401
func TestWebhookRejectsOldToken(t *testing.T)           // iat 6 minutes ago → 401
func TestSyncUpdatesAvailableDispatchesSync(t *testing.T) // {"webhook_type":"TRANSACTIONS","webhook_code":"SYNC_UPDATES_AVAILABLE","item_id":X} → 200, queuetest AssertPushed SyncItem for that item
func TestItemLoginRequiredWebhookMarksItem(t *testing.T) // ITEM/ERROR with error_code ITEM_LOGIN_REQUIRED → status login_required
func TestPendingExpirationAndRevokedWebhooks(t *testing.T) // ITEM/PENDING_EXPIRATION, PENDING_DISCONNECT → last_error set, status unchanged; USER_PERMISSION_REVOKED → status error
func TestUnknownItemOrTypeIsAcknowledged(t *testing.T)  // 200, nothing changed
```

- [ ] **Step 2: Run** → FAIL. **Step 3: Implement** handler: read raw body, verify, decode, act, return 200 quickly (dispatch only — no Plaid calls in the request). **Step 4: Run** → PASS.
- [ ] **Step 5: Commit** `git commit -m "feat(web): verified Plaid webhooks"`

---

### Task 9: Schedule, `plaid:sync` command, transactions list

**Files:**
- Modify: `apps/web/commands/schedule.go`
- Create: `apps/web/commands/plaid_sync.go` (via `laravel make:command plaid:sync`), `handlers/transactions/transactions.go`, `resources/js/pages/Transactions/Index.tsx`
- Modify: `routes/web.go`, dashboard/nav links (Accounts, Transactions, Members)
- Test: `tests/feature/schedule_test.go`, `tests/feature/plaid_sync_command_test.go`, `tests/feature/transactions_test.go`

**Interfaces:**
- Consumes: `banksync.SyncItem`, `jobs.SyncItem`.
- Produces: schedule task named `plaid-sync`, `Cron("0 */4 * * *")`, `WithoutOverlapping()`, dispatching `jobs.SyncItem` for items with status `active` and `environment` == current env. Command `plaid:sync [--item=ID]` runs `banksync.SyncItem` synchronously and prints per item: institution, added/modified/removed, update status. Route GET `/transactions` (`transactions`).

- [ ] **Step 1: Failing tests**

```go
func TestScheduledSyncDispatchesActiveItemsInCurrentEnv(t *testing.T) // items: active sandbox, login_required sandbox, active production → only the first pushed
func TestPlaidSyncCommand(t *testing.T)            // fake Plaid; client.Command("plaid:sync").AssertSuccessful(); output contains institution name and "added 3"
func TestPlaidSyncCommandSingleItem(t *testing.T)  // --item=ID only syncs that item
func TestTransactionsListPaginatedNewestFirst(t *testing.T) // 30 txns → AssertInertia("Transactions/Index"), page 1 has 25 rows, first row is the newest date; props include account name, category name, amount as string, pending flag
func TestTransactionsHiddenAccountsExcluded(t *testing.T)
func TestTransactionsRequireAuth(t *testing.T)
func TestTransactionsScopedToGroup(t *testing.T)   // B sees none of A's transactions
```

- [ ] **Step 2: Run** → FAIL. **Step 3: Implement.** Transactions page: read-only table (date, description = merchant_name or name, account, category, amount formatted from the decimal string, pending badge), simple pagination; amounts shown as money out positive per Plaid sign with a minus for inflows (design later). **Step 4: Run** → PASS; `npm run check && npm run build`.
- [ ] **Step 5: Commit** `git commit -m "feat(web): scheduled sync, plaid:sync command, transactions list"`

---

### Task 10: Sandbox end-to-end verification and publish

**Files:**
- Modify: `README.md` (run/verify instructions confirmed by this task), `docs/superpowers/specs/2026-12-08-finance-app-design.md` (webhook path `/api/webhooks/plaid` if changed in Task 8)

- [ ] **Step 1: Fresh run**

```bash
cd apps/web && laravel migrate:fresh
laravel user:create --name=Owner --email=<owner email, entered by the owner> 
laravel dev            # app + queue worker + Vite
laravel schedule:work  # second terminal
```

- [ ] **Step 2: Link a Sandbox institution** (`PLAID_ENV=sandbox`): log in, Accounts → Link → First Platypus Bank (`ins_109508`), username `user_transactions_dynamic`, any password.
Expected: accounts appear; item status active; within minutes transactions appear on /transactions; categories created; `update_status` reaches `HISTORICAL_UPDATE_COMPLETE` (re-dispatch polling observed in worker logs).

- [ ] **Step 3: Exercise the rest:** Sync now; `laravel plaid:sync`; Reconnect path (Sandbox: `/sandbox/item/reset_login` via a one-off curl with Sandbox keys, then Reconnect); invite flow in a private window; logout. Confirm no access token in browser devtools network responses.

- [ ] **Step 4: Full checks** `go vet ./... && go test ./... && npm run check && npm run build` → all pass. Security spot-checks: response headers present in the browser; `ls -l storage/database.sqlite` shows `-rw-------` (chmod 600 if not); README tells the owner to back up `APP_KEY` (losing it = relinking banks = Trial slots).

- [ ] **Step 5: Commit and push** `git commit -m "docs: verified Sandbox setup instructions" && git push`; confirm CI green with `gh run list --limit 1`.

- [ ] **Step 6: Hand back to owner** — report: what works, Sandbox evidence, open issues, and that Production linking (switch `PLAID_ENV=production`, link real banks) is the owner's step.
