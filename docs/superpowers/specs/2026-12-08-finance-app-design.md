# PersonalFinance (Laravel Go + Plaid) — Design

Date: 2026-12-08
Status: approved 2026-12-08. First build = fundamentals (stages 1–2: setup, auth, Plaid). UI flow design in a later session.

## Intent

**PersonalFinance** — a personal/household finance web app (public repo
`TheForce00/PersonalFinance`, local folder `~/projects/finance/PersonalFinance/`) that pulls bank and card transactions from Plaid
(Production, **Trial plan**), categorizes them, and keeps money going out **steady and
predictable**: classic monthly budgeting per category (a budget is the "spend goal" for
fuel, utilities, phone, rent, insurance…), plus **savings goals** for specific things
(a trip), and views that show how actual outflow tracks against both. Stand-alone and deliberately decoupled from "My Family
Book"; integration is a later, separate decision.

Second purpose, equally important: the owner knows Laravel (PHP) and is job-hunting
for Go roles. The app is built on **Laravel Go** (Laravel's official Go framework,
0.x beta, https://laravel.com/go/docs) and must follow its documented conventions
exactly, so the codebase doubles as a portfolio piece showing idiomatic Laravel Go.

## Goals

1. Link up to 10 real institutions through Plaid Link (Trial cap) and import the
   maximum transaction history Plaid allows (730 days requested at link time).
2. Keep transactions current automatically (scheduled sync) and on demand ("Sync now").
3. Categorize every transaction: Plaid's category by default, owner overrides, and
   owner-defined rules that apply automatically to future transactions and, on request,
   to existing ones.
4. Classic budgeting: a monthly budget (spend goal) per category at any level of the
   category tree. Dashboard shows, per budget and in total, actual vs. budget this
   month, projected month-end, and month-over-month variation (trend), so drifting
   costs stand out.
5. Savings goals (birthday present, cruise, camping trip): target amount and date,
   required monthly saving shown alongside budgets, progress tracked as a ledger of
   contributions and withdrawals, each goal backed by a pool of all accounts or by
   specific account(s).
6. Category tree of any depth (Home → Utilities → Electric); users create, rename and
   move categories; every report can be run on any node and includes its subtree only.
7. Split a transaction across categories by hand (step toward receipt splitting).
8. Multi-month bills (e.g. insurance paid every 6 months): flagged as a multi-month
   payment that recurs every N months, with the next expected date; shown on their
   actual date or spread over N months; views toggle between actual / spread / hidden.
   Income is categorized in the same tree (Income → Salary → Employer…).
9. Real user accounts (email + password) organized in **user groups**: all data
   belongs to a user group; every user is in one (a solo user gets a group of one
   automatically); others join by **invitation**. "User group" is deliberately broad
   (household, partner, accountant…; "family" when integrating with My Family Book).
   Each account also records its owning user. Sharing permissions are roadmap only.
10. Plaid webhooks when the app is reachable (Tailscale Funnel), polling as fallback.
11. SQLite now; switching to Postgres later is a config + driver change, no code rewrite.
12. Codebase follows Laravel Go conventions to the letter (structure, handlers,
   models, migrations, jobs, commands, services, tests, Inertia front end).

## Non-goals (v1)

- Docker / containers. Host tooling per the docs first; a container setup is a later,
  separate piece of work.
- `/transactions/refresh` (per-call fee) and `/accounts/balance/get` (per-call fee).
  Balances come free from `/transactions/sync` / `/accounts/get` (cached).
- Account sharing permissions between users (read/categorize all, specific accounts
  only, private transactions) — roadmap (`docs/ROADMAP.md`).
- Statement upload/parsing for non-Plaid accounts — roadmap. v1 schema allows
  non-Plaid accounts and transactions so it slots in without rework.
- Receipt capture and receipt splitting (mobile app, React Native/Expo, after the web app) —
  roadmap. Plaid does not itemize or split receipts; that will be our own feature.
- Password reset/email, envelope budgeting, investments/holdings.
- MCP server for trusted/untrusted agents, agentic workflows, triggering workflows
  from the owner's inbox assistant — roadmap.
- Pulling itemized purchases from Walmart/Costco/Sam's — roadmap.
- Deployment (Proxmox + Tailscale), Docker, Laravel Cloud — roadmap; v1 runs locally
  but webhook support is built in.

## Anti-goals (failure even if it "works")

- **Burning Trial slots.** Every link is permanent against the 10-Item cap;
  `/item/remove` does not free a slot. All development and tests use Plaid **Sandbox**.
  Production is used only when the owner deliberately links real accounts.
- **Linking with < 730 days.** History length is fixed at link time; fixing it costs
  another slot. The link token must always request 730.
- **Losing manual work on resync.** A transaction the owner re-categorized keeps that
  category through Plaid `modified` updates and pending→posted transitions.
- **Double-counting.** Credit-card payments and transfers between the owner's own
  accounts must not count as spending.
- **Leaking secrets.** Plaid access tokens encrypted at rest, never logged, never sent
  to the browser. `.env` never committed.
- Deviating from Laravel Go conventions for convenience.

## Repository & licensing

- Monorepo `PersonalFinance/`: `README.md`, `REGISTRY.md` (apps, tools and
  dependencies with their licenses), `docs/` (design, roadmap, plans), `apps/web/`
  (the Laravel Go app; the future MCP server lives inside it), `apps/mobile/` later,
  `.github/workflows/` with per-app CI.
- The parent `~/projects/finance/` (owner's base README, `.env.tmp`) is **not** in git.
- **No license for now** (all rights reserved; public for viewing as a resume piece).
  README states this. A license may be added later; owner may also go private/closed.
- Dependencies are permissive (Laravel Go reportedly MIT — confirm from its repo and
  record in `REGISTRY.md`; React/Inertia/Tailwind MIT), so they don't constrain this.
- Plaid's category taxonomy CSV is **not** committed (no redistribution terms found).
  Categories are created on first sight from transactions' Plaid category (see below).
- Secrets: `.env` (gitignored) holds `PLAID_CLIENT_ID`, `PLAID_SANDBOX_SECRET`,
  `PLAID_PRODUCTION_SECRET`, with `PLAID_ENV` choosing; `.env.example` alongside with
  names only. Keys come from the owner's `.env.tmp`, which is then emptied but kept.

## Constraints

- Laravel Go 0.x beta: Go ≥ 1.27, Node LTS, Git, `laravel` CLI
  (`curl -fsSL https://laravel.com/install.sh | sh`). None of Go/Node/CLI are installed
  yet; machine is macOS arm64 with Homebrew assumed.
- Project created with `laravel new <name> --go` (Inertia + React + TypeScript +
  Tailwind + Vite Plus starter; Go module named `app`).
- Plaid Trial: 10 Production Items total, ever. Products available include
  Transactions. OAuth institutions (Chase, BofA, Wells, Capital One…) work on desktop
  web via Link's popup without a `redirect_uri` (Production redirect URIs must be
  HTTPS, so none is configured).
- Some institutions cap history regardless of request (e.g., Capital One: 90 days).
- Plaid rate limits (`/transactions/sync` 50/min/Item) are far above our needs.
- Transactions enabled after 2025-12-03 → Personal Finance Category **v2** only.

## Approaches considered

### Development environment

| Option | Trade-off |
|---|---|
| A. Sail-style dev container (custom; Laravel Go has no Sail) | No host installs; slower macOS bind mounts, `laravel dev` file-watch risk, not in Laravel Go docs |
| **B. Host tooling per docs (chosen)** | Matches docs exactly, fastest loop; requires Homebrew Go/Node on the Mac |
| C. Both | Most to maintain |

**Chosen: B** — owner: "Follow their conventions exactly first." Docker comes later.

### Categorization & budgeting

| Option | Trade-off |
|---|---|
| **A. Plaid categories + overrides + rules + monthly limit per category (chosen)** | Works immediately; taxonomy is Plaid's |
| B. Fully custom category list mapped by rules | Full control; nothing categorized until set up |
| C. Envelope budgeting with rollover | More to use and build |

**Chosen: A** — owner confirmed ("good start"). Budgets are framed as **spend goals**
for predictable outflow.

### Plaid client

| Option | Trade-off |
|---|---|
| **Laravel Go `httpclient` against Plaid's JSON API (chosen)** | Idiomatic Laravel Go; testable with `httpclienttest` fakes; we write request/response structs for ~7 endpoints |
| Official `github.com/plaid/plaid-go/v51` SDK | Generated types for free; its own HTTP client bypasses Laravel's fakes, so tests need a hand-written interface + fake; heavy dependency |

**Chosen: `httpclient`** — Claude's call. Keeps everything on documented Laravel Go
APIs and is the better learning/portfolio artifact.

## Design

### Architecture: modular monolith

One Laravel Go codebase and binary, run as separate processes: web server (`./app`),
queue worker (`./app queue:work`), scheduler (`./app schedule:run`). The webhook
handler only verifies the request and enqueues a job (fast ack); the worker does the
Plaid calls and DB writes. Domain logic lives in packages named for what they provide
(Plaid client, sync, categorization, budgeting, savings) that take `ctx` and never
import handlers, so handlers, jobs, commands and a future JSON API/MCP all call the
same code. Microservices were considered and rejected for v1: one household's load is
tiny, they'd share one database anyway, and they'd add network calls, inter-service
auth, deploy and observability overhead, and break the single-app Laravel Go model.
Candidates for extraction later, only if justified: the MCP endpoint for untrusted
agents (security boundary), statement/receipt parsing (heavy or non-Go dependencies),
and the public webhook receiver (smallest internet-facing surface).

### Environments & configuration

- `.env`: `DATABASE_URL=sqlite:storage/database.sqlite`, `PLAID_ENV=sandbox|production`,
  `PLAID_CLIENT_ID`, `PLAID_SANDBOX_SECRET`, `PLAID_PRODUCTION_SECRET` (`PLAID_ENV` picks one).
- Typed `Plaid` config struct read in `services.New` via `env.String(...)` with empty
  fallbacks; fail at call time if missing (docs convention).
- SQLite driver: swap `postgres.Driver` → `sqlite.Driver` in `bootstrap/app.go`.
  Postgres later = swap back + change `DATABASE_URL`. No raw SQL that is SQLite-only;
  month filtering uses date ranges (`WhereBetween` on `date`), not SQLite functions.
- Tests: SQLite in-memory per client (documented default for SQLite), queue `sync`.

### Plaid integration package

A package (e.g. `plaid/`) exposing a concurrency-safe client built on
`httpclient.BaseURL(<sandbox|production host>)` with `PLAID-CLIENT-ID`/`PLAID-SECRET`
headers, timeouts and retry. Registered in `services.Services` and reached via
`services.From(ctx).Plaid`. Endpoints used:

- `/link/token/create` — `products: ["transactions"]`, `transactions.days_requested: 730`,
  `country_codes: ["US"]`, `language: "en"`, `user.client_user_id` = app user ID (no PII),
  no `redirect_uri`. Update mode: same call with `access_token`, no products.
- `/item/public_token/exchange`
- `/item/get` (institution id/name, item status)
- `/accounts/get` (accounts + cached balances, free)
- `/transactions/sync` (`count: 500`, cursor-based)
- `/item/remove` (owner-initiated "remove connection"; UI warns slot is not freed)

Errors decoded into a typed Plaid error (`error_type`, `error_code`, message) so
callers can branch on `ITEM_LOGIN_REQUIRED`, `ITEM_NOT_FOUND`, etc.

### Data model (migrations via `laravel make:migration`, models in `models/`)

**Primary keys: UUIDv7 everywhere** (`uuid.UUID` id, generated by Laravel Go on
create; FKs via `ForeignUUID`), including `users` (the starter migration is changed
before it first runs). Chosen over int64 auto-increment (enumerable, leaks row counts)
and over int64 + separate public UUID (two identifiers to keep straight, easy to leak
the internal one). v7 is time-ordered, so index locality stays good. IDs are not a
security control on their own: tenant scoping and authorization are. Framework-owned
tables (queue, sessions, cache) keep the framework's own keys. Plaid's own IDs stay as
separate unique string columns.

- **users** — starter table.
- **user_groups** — `name`, timestamps. The tenant: every query is scoped to the
  current user's group.
- **user_group_members** — `user_group_id` FK, `user_id` FK, `role` (`owner` |
  `member`), timestamps; **unique `user_id` in v1** (one group per user). Dropping that
  constraint later allows multi-group membership (e.g. an accountant) with a switcher.
- **Every data table below carries `user_group_id`** (FK, indexed): `plaid_items`,
  `accounts`, `categories`, `transactions`, `category_rules`, `budgets`,
  `savings_goals`, `invitations`. Child rows (`transaction_splits`,
  `savings_goal_accounts`, `savings_entries`) are reached through a scoped parent.
  Unique constraints that were global become per-group where meaningful (e.g.
  `categories (user_group_id, plaid_detailed)`); Plaid IDs stay globally unique.
- **plaid_items** — `user_id` FK, `environment` (`sandbox` | `production`), `item_id` (unique), `access_token`
  (`crypt.Encrypted[string]`, text, `json:"-"`), `institution_id`, `institution_name`,
  `sync_cursor` (nullable text), `update_status` (Plaid `transactions_update_status`),
  `status` (`active` | `login_required` | `error` | `removed`), `last_error` (nullable),
  `last_synced_at` (nullable), timestamps.
- **accounts** — `user_id` FK (owner), `source` (`plaid` | `manual`),
  `plaid_item_id` (nullable FK), `plaid_account_id` (nullable, unique when set), `name`,
  `official_name`, `mask`, `type`, `subtype`, `current_balance`, `available_balance`,
  `credit_limit` (`numeric.Decimal`, nullable), `iso_currency_code`, `hidden` bool,
  timestamps.
- **categories** — `parent_id` (nullable self FK, **any depth**), `name`, `position`,
  `plaid_detailed` (nullable, unique when set — maps Plaid's category to this node no
  matter where it's moved or what it's renamed to), `kind` (`expense` | `income` |
  `transfer`, editable), timestamps. Created **on first sight**: when a transaction
  arrives with a Plaid primary/detailed pair that has no category yet, the app creates
  the primary (parent) and detailed (child) nodes with readable names and default
  `kind`. Only categories actually used appear; users then reshape the tree.
  Users can create, rename, move (change parent; cycles rejected) and delete
  (must reassign its transactions, rules and budgets first; children move up).
  Group-wide. Subtree lookups are done in Go over the (small) category table, so
  no recursive SQL and nothing SQLite/Postgres-specific.
- **transactions** — `account_id` FK, `source` (`plaid` | `manual` | `import`),
  `plaid_transaction_id` (nullable, unique when set),
  `pending_transaction_id` (nullable), `pending` bool, `amount` (`numeric.Decimal`,
  Plaid sign: positive = money out), `iso_currency_code`, `date`, `authorized_date`
  (nullable), `name`, `merchant_name` (nullable), `plaid_category_primary`,
  `plaid_category_detailed`, `plaid_category_confidence`, `category_id` FK (effective
  category), `category_source` (`plaid` | `rule` | `manual`), `category_rule_id`
  (nullable FK, `null on delete`, which rule set it), `notes` (nullable),
  `period_months` (nullable int; when set the transaction is flagged **multi-month
  payment, recurs every N months**: UI badge, next expected date = `date` + N months,
  and the amount can be shown spread evenly over the N months starting at `date`),
  `raw` (`db.JSON`, full Plaid payload for future use), timestamps.
- **transaction_splits** — `transaction_id` FK (cascade), `category_id` FK, `amount`
  (`numeric.Decimal`), `notes`, timestamps. When a transaction has splits they must sum
  to its amount and they replace its category in all reports. Split rows are always
  treated as `manual` (sync never touches them; pending→posted carries them over).
- **category_rules** — `field` (`merchant_name` | `name`), `operator` (`equals` |
  `contains`), `pattern`, `category_id` FK, `period_months` (nullable — e.g. "Progressive
  → Insurance, multi-month payment every 6 months"), `priority` int, timestamps.
- **budgets** — `category_id` FK (unique), `monthly_amount` (`numeric.Decimal`),
  timestamps. One monthly budget (spend goal) per category, at any tree level; actuals
  for a node include its whole subtree. If children's budgets exceed the parent's, the
  UI warns. Group-wide.
- **savings_goals** — `name`, `target_amount`, `target_date` (nullable), `status`
  (`active` | `reached` | `archived`), `funding` (`pooled` = all non-hidden accounts |
  `accounts` = specific accounts), timestamps. Required monthly saving =
  remaining ÷ months left. Balance = sum of its ledger entries.
- **savings_goal_accounts** — `savings_goal_id`, `account_id` (unique pair). Goals with
  `funding = accounts` list the accounts that hold their money. An account backing
  exactly one goal is that goal's dedicated account (e.g. Chime → Cruise); several goals
  on one account share it (e.g. personal checking → Camping + Birthday).
- **savings_entries** — ledger: `savings_goal_id`, `user_id`, `kind` (`contribution` |
  `withdrawal` | `adjustment`), `amount` (`numeric.Decimal`, signed), `date`,
  `transaction_id` (nullable FK — the spending it paid for), `note`, timestamps.
- Queue tables via `queue.CreateTables(ctx)` migration (database queue driver).

### Categorization rules

On every insert/modify of a transaction:
1. `category_source = manual` → never changed by sync.
2. Else first matching rule by `priority` (case-insensitive) → `rule`.
3. Else Plaid `detailed` → its category (created on first sight) → `plaid`.

Pending→posted: Plaid removes the pending row and adds a posted row with
`pending_transaction_id`. If the removed pending row was `manual`, its category and
notes carry over to the posted row.

Creating a rule (from the rules page, or the "always categorize this merchant" checkbox
when re-categorizing) offers "apply to existing non-manual transactions" (opt-in).
*Claude's call:* editing, reordering or deleting a rule never silently changes
already-categorized transactions; each rule has an explicit "re-apply" action, and
`category_rule_id` records which rule set a transaction's category.

### Spending & spend-goal math

- Spending for a month = sum of `amount > 0` in `expense`-kind categories, plus
  refunds (`amount < 0` in expense categories) netted against them.
- Income = `-amount` for `income`-kind categories.
- `transfer`-kind categories are excluded from both, avoiding double-counting card
  payments and moves between own accounts. *Claude's call* on seeded defaults:
  `TRANSFER_IN`, `TRANSFER_OUT` and `LOAN_PAYMENTS_CREDIT_CARD_PAYMENT` → `transfer`;
  other `LOAN_PAYMENTS_*` (mortgage, car, student) → `expense`; `INCOME` → `income`;
  everything else → `expense`. Payments to people that Plaid labels as transfers
  (e.g., Zelle rent) are fixed with a rule to an expense category; the owner can also
  change any category's kind. Automatic pairing of matching transfers across linked
  accounts is out of scope for v1.
- Hidden accounts are excluded from all totals.
- Savings goals (owner-approved approach A+B; no real money moves, the app tracks it):
  - **Contribute** manually any time, or via the **month-end suggestion**: leftover =
    income − spending for the closed month; the app proposes allocating a set % of it
    (user-group setting) across active goals, split evenly by default or by per-goal
    % / dollar amounts; the user confirms or edits, creating contribution entries.
  - **Withdraw (reconcile)**: when a transaction is paid from savings, the user marks
    it "paid from savings" and chooses how to draw it down across the goals that share
    the paying account (or all pooled goals): **split evenly** (default), **one goal**,
    **% per goal**, or **dollar amount per goal**; must total the transaction amount.
  - **Reality check**: for each account, the sum of balances of goals it backs vs. the
    account's current balance (and for pooled goals, vs. total balance); warn when goals
    exceed the money actually there.
- Every total is computed for a category node = node + all descendants; split rows
  count toward their own categories.
- Spread display: a transaction (or split) with `period_months = N` contributes
  amount ÷ N to each of N months in "spread" mode, its full amount on its date in
  "actual" mode, and nothing in "hide" mode. Every report/chart page has this toggle
  (default per page is the builder's call; remembered per user per page).
- Pending transactions are shown and included in month totals.

### Webhooks

`POST /api/webhooks/plaid` (no session/CSRF; verified with Plaid's `Plaid-Verification`
JWT via `/webhook_verification_key/get`). Handles `SYNC_UPDATES_AVAILABLE` → dispatch
`SyncItem`; `ITEM` `ERROR`/`PENDING_EXPIRATION`/`USER_PERMISSION_REVOKED` → update item
status. Webhook URL is passed in `/link/token/create` only when `PLAID_WEBHOOK_URL` is
set. Locally there is none, so polling covers it. Planned exposure: app on the tailnet
(`tailscale serve`), only `/api/webhooks/plaid` public via Funnel.

### Sync

- **Job `SyncItem{PlaidItemID}`** (`laravel make:job`): loads item, loops
  `/transactions/sync` from stored cursor with `count: 500` until `has_more` false,
  collecting all pages in memory; on `TRANSACTIONS_SYNC_MUTATION_DURING_PAGINATION`
  restarts from the original cursor. Then in one `db.Transaction`: upsert accounts &
  balances, upsert `added`/`modified` (by `plaid_transaction_id`), delete `removed`,
  apply categorization, save `next_cursor`, `update_status`, `last_synced_at`.
  `ITEM_LOGIN_REQUIRED` → status `login_required` (UI shows "Reconnect" via update mode).
  `JobOptions`: a few tries with backoff.
- **Historical backfill polling:** while `update_status` is not
  `HISTORICAL_UPDATE_COMPLETE`, the job re-dispatches itself with a 5-minute delay
  (Plaid's 730-day pull can take minutes to hours).
- **Schedule** (`commands/schedule.go`): every 4 hours, dispatch `SyncItem` for each
  `active` item whose `environment` matches the current `PLAID_ENV`, `WithoutOverlapping()`. Plaid itself refreshes institutions 1–4×/day.
- **"Sync now"** button per item and globally.
- **Console commands** (`laravel make:command`): `plaid:sync [--item=]`,
  `user:create` (creates a user from the CLI; bootstrap path for the first account),
  (no category seeding: categories are created on first sight).
- Running locally: `laravel dev` (app + queue worker + Vite) and `laravel schedule:work`.

### Auth

Starter ships `User` model + session middleware but no login routes. Build: login page
(`auth.Attempt`, rate-limited), logout, `auth.Authenticate{}` around all app routes,
`auth.RedirectIfAuthenticated{}` on login, profile/password change. How new users are
created: **invitations** — a logged-in user creates an invite (single-use, expiring,
token stored hashed); the app shows a link to copy (no mail server in v1); the invitee
sets name + password. No public sign-up. The first account comes from `user:create`.
Invitations attach the
invitee to the inviter's user group as `member`; `user:create` creates a new group of
one with the user as `owner`. Owners invite/revoke; v1 visibility: every member of a
group sees and can categorize all of that group's accounts (sharing rules are roadmap).
**Isolation:** no handler, job, command or query may read or write another group's
rows; jobs carry IDs and re-check the group.

### Pages (Inertia React, `resources/js/pages/`)

- **Login**
- **Dashboard** — month picker; income, spending, net; per-goal actual vs. goal
  bars (over-goal highlighted), projected month-end; recent transactions.
- **Transactions** — paginated list; filters: month/date range, account, category,
  text search; inline category change with "always categorize this merchant" checkbox;
  notes.
- **Accounts** — institutions and their accounts, balances, status, last sync,
  "Sync now", "Reconnect" (update mode), "Remove", hide/unhide account; "Link account"
  button (react-plaid-link) with **Trial slot counter (N of 10 used)** — counts
  `production` items ever created, including removed ones (owner confirmed 0 slots
  used outside this app) — and a
  confirmation warning that linking permanently uses a slot; warn if the institution is
  already linked.
- **Transaction detail** — split editor (add rows, must balance), multi-month payment
  flag (every N months, next expected date), "paid from savings" with the allocation
  dialog (even / one goal / % / amounts).
- **Categories & Rules** — category tree (add, rename, drag/move to new parent,
  delete with reassignment), rule list (add/edit/delete/reorder, apply to existing).
- **Budgets** — monthly budget per category node; actual vs. budget, projected
  month-end, last 12 months trend; group total outflow vs. total budget;
  actual/spread/hide toggle.
- **Savings goals** — goals with progress, required monthly saving, funding
  (pooled or which accounts), ledger, contribute, month-end allocation suggestion,
  per-account reality check.
- **Reports** — pick any category node and a date range: totals by month and by child
  category; actual/spread/hide toggle.
- **Group** — members and roles, invitations.

Link flow: front end requests a link token (POST) → opens Plaid Link → `onSuccess`
posts `public_token` + institution metadata → server exchanges, stores item (token
encrypted), fetches `/item/get` + `/accounts/get`, dispatches `SyncItem` → redirect to
Accounts with a flash message. Access tokens never leave the server.

### Security baseline (from day one)

- **Tenancy & authorization:** every query scoped to the current user group; route
  models loaded through a scoped finder (404 if not in group); owner-only actions
  checked server-side. Tests prove cross-group access fails.
- **Identifiers:** UUIDv7 keys, no sequential IDs in URLs or JSON.
- **Auth:** passwords hashed by the framework, minimum 12 characters; login
  rate-limited; session regenerated on login and invalidated on logout; invite tokens
  random 256-bit, stored as SHA-256, single-use, 7-day expiry; no public sign-up.
- **Sessions & cookies:** encrypted session cookie, `HttpOnly`, `SameSite=Lax`,
  `Secure` whenever served over HTTPS; CSRF protection on all browser POST/PUT/PATCH/
  DELETE (verify the framework's CSRF middleware is on; only the Plaid webhook route
  is exempt and it is JWT-verified instead).
- **Security headers middleware:** `Content-Security-Policy` (self + Plaid Link's
  required `cdn.plaid.com` script/frame and `*.plaid.com` connect sources),
  `X-Content-Type-Options: nosniff`, `Referrer-Policy: strict-origin-when-cross-origin`,
  `frame-ancestors 'none'`, `Permissions-Policy` minimal, HSTS when on HTTPS.
- **Secrets:** `.env` never committed; Plaid access tokens encrypted with `APP_KEY`
  (`crypt.Encrypted`), never logged or sent to the browser. **`APP_KEY` must be backed
  up**: losing it makes stored access tokens unreadable, and relinking costs Trial
  slots. Key rotation via `APP_PREVIOUS_KEYS`.
- **Input:** validate into form structs, copy allowed fields only (no mass
  assignment); allow-listed sort/filter columns.
- **Errors & logs:** `APP_DEBUG=false` outside local; no stack traces to users; no
  tokens, secrets or full Plaid payloads in logs.
- **Webhooks:** Plaid JWT (ES256) verified, body hash checked, 5-minute freshness.
- **Supply chain & repo:** CI runs `govulncheck`, `npm audit --audit-level=high`, and a
  secret scan (gitleaks); Dependabot for Go modules, npm and Actions; GitHub secret
  scanning + push protection enabled on the public repo; `SECURITY.md` explains how to
  report issues.
- **Data at rest:** SQLite file permissions 0600; encrypted backups come with
  deployment (roadmap).
- **Roadmap:** two-factor auth (TOTP/passkeys), security audit log, session/device
  list.

### Testing

- Feature tests (`tests/feature`, `tests.New(t)`): every handler, auth redirects,
  validation, Inertia component/props assertions.
- Plaid faked with `httpclienttest` + `PreventStrayRequests()`; fixtures modeled on
  Plaid's documented response shapes.
- Sync logic tests: pagination, mutation restart, added/modified/removed,
  pending→posted carrying manual category, manual category preserved on modify,
  `ITEM_LOGIN_REQUIRED` handling, backfill re-dispatch.
- Plain Go unit tests beside code for rule matching and spend-goal math.
- Manual end-to-end against Plaid **Sandbox** (`user_good`/`pass_good`, or
  `user_transactions_dynamic` for realistic data) before ever switching to Production.

### Conventions checklist (from Laravel Go docs)

Generators (`make:migration`, `make:job`, `make:command`) for files they cover;
handlers as `func(r *web.Request) *web.Response` in `handlers/<resource>/`; validation
via form structs with `Rules()` and `r.Validate[T]()`; `numeric.Decimal` for money;
`date.Now(ctx)` not `time.Now()`; `slog.*Context` logging; `r.Background`/`task.Run`
not bare goroutines; services concurrency-safe, no per-request state; context-first
APIs; packages named for what they provide; forward-only migrations.

## Rollout

1. Install Go, Node, `laravel` CLI; create `~/projects/finance/PersonalFinance/` (git
   repo, `TheForce00/PersonalFinance`, public), move `docs/` into it, create the app at
   `apps/web` with `laravel new web --go`; switch to SQLite.
2. Build and test entirely against Sandbox.
3. Owner switches `.env` to Production keys, logs in, links real accounts
   (owner-driven step; Claude does not link Production accounts). Sandbox items stay in
   the DB, tagged `sandbox`, and are hidden and never synced in production mode; the
   owner may also start from a fresh DB (`laravel migrate:fresh`) before linking.

## Left to the builder

- Exact package names (within the "named for what they provide" rule), file split,
  React component structure and styling within the starter's Tailwind setup.
- Pagination sizes, sync interval tweaks, retry counts.
- Exact CI workflow contents.
