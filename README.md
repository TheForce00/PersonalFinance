# PersonalFinance

A personal/household finance web app that pulls bank and card transactions from
[Plaid](https://plaid.com), categorizes them, and keeps money going out steady and
predictable: a monthly budget (spend goal) per category, savings goals for specific
things (a trip, a present), and views that show how actual outflow tracks against both.

It is built on [Laravel for Go](https://laravel.com/go/docs) (0.x beta) and follows the
framework's documented conventions closely, so the codebase also serves as an example
of idiomatic Laravel Go.

> **Status:** early development. Working today: login and user groups with invitations,
> linking banks with Plaid Link, transaction import (Transactions sync, webhooks and a
> 4-hourly schedule), and a transactions list. Budgets, savings goals and reports are
> next (see the [roadmap](docs/ROADMAP.md)).

## Stack

- Go 1.27+ with Laravel for Go (`go.laravel.com`)
- Inertia + React + TypeScript + Tailwind CSS, bundled with Vite Plus
- SQLite (Postgres later is a driver + `DATABASE_URL` change)
- Plaid API (Transactions) via Plaid Link

## Repository layout

| Path | What it holds |
| --- | --- |
| `apps/web/` | The Laravel Go web app |
| `docs/` | Design spec, plans and roadmap |
| `.github/workflows/` | CI per app |
| `REGISTRY.md` | Apps, tools and dependencies with their licenses |
| `SECURITY.md` | How to report a vulnerability |

## Running locally

Requirements: Go 1.27+, Node.js LTS, Git, and the `laravel` CLI
(`curl -fsSL https://laravel.com/install.sh | sh`).

First run:

```shell
cd apps/web
cp .env.example .env          # then fill in PLAID_CLIENT_ID and PLAID_SANDBOX_SECRET
laravel key:generate          # sets APP_KEY — back it up now (see below)
npm install
laravel migrate               # creates storage/database.sqlite
chmod 600 storage/database.sqlite
laravel user:create           # your account and its user group; prompts for name, email and password
```

Every time, in one terminal:

```shell
cd apps/web
laravel dev                   # web server (http://localhost:8000), queue worker and Vite
```

and in a second terminal:

```shell
cd apps/web
laravel schedule:work         # runs scheduled tasks (Plaid sync every 4 hours)
```

After pulling new commits, run `laravel migrate` (and `npm install` if
`package-lock.json` changed) before `laravel dev`.

Tests: `go vet ./... && go test ./...` (SQLite in memory). Front end checks:
`npm run check` and `npm run build`.

Admin commands:

- `laravel plaid:sync [--item=<id>]` syncs Plaid items right away, without the queue,
  and prints what changed.
- `laravel plaid:sandbox-reset-login --item=<id>` makes a Sandbox item require a new
  login, to try **Reconnect**. It refuses to run unless both `PLAID_ENV` and the item
  are Sandbox.

### Back up `APP_KEY`

Plaid access tokens are stored encrypted with `APP_KEY`. Copy `APP_KEY` from
`apps/web/.env` into your password manager. If you lose it, the stored tokens can't be
decrypted, and every bank has to be linked again — and in Production each new link
uses one of the Trial plan's 10 Items for good. To rotate the key, move the old one to
`APP_PREVIOUS_KEYS` rather than deleting it.

### Database file permissions

`storage/database.sqlite` holds your transactions, sessions and the encrypted Plaid
tokens, so it should be readable by your user only (`-rw-------`). `laravel migrate`
creates a new database file with your umask (usually `-rw-r--r--`), so run
`chmod 600 storage/database.sqlite` once after it is created. `laravel migrate` and
`migrate:fresh` on an existing file keep its permissions.

## Plaid: Sandbox first

> **Warning:** the Plaid Trial plan allows **10 Production Items, ever**. Removing an
> Item does not free its slot. Keep `PLAID_ENV=sandbox` for all development and
> testing; switch to `production` only when you deliberately link a real account.

To try the app in Sandbox (`PLAID_ENV=sandbox`, the default):

1. Log in, open **Accounts** and click **Link account**.
2. In Plaid Link choose **Continue without phone number**, search for
   **First Platypus Bank** (`ins_109508`) and pick the plain (non-OAuth) entry.
3. Username `user_transactions_dynamic`, password `pass_good`. Continue, then
   **Share data** and **Finish without saving**.
4. The accounts show up right away; the first import runs on the queue worker and the
   transactions appear on **Transactions** within seconds (Sandbox reports the full
   history at once).
5. **Sync now** queues another sync. To try **Reconnect**, put the item into
   `ITEM_LOGIN_REQUIRED` with `laravel plaid:sandbox-reset-login --item=<id>` (list the IDs
   with `sqlite3 storage/database.sqlite "select id, institution_name from plaid_items"`),
   click **Sync now** (or run `laravel plaid:sync`) so the card shows **Sign-in needed**,
   then click **Reconnect** and enter `pass_good`.

### Webhooks

Plaid webhooks arrive at `POST /api/webhooks/plaid` (no session or CSRF; every request
is verified with Plaid's signed `Plaid-Verification` JWT). Set `PLAID_WEBHOOK_URL` to
the public URL of that path (for example through Tailscale Funnel); new links then
register it. Without it the app still works: the 4-hourly schedule, **Sync now** and
`laravel plaid:sync` keep data current.

### Going to Production

When Sandbox works for you: set `PLAID_PRODUCTION_SECRET`, switch `PLAID_ENV=production`
and link your real banks. The Accounts page then shows how many of the 10 Trial slots
are used.

## Documentation

- [Design spec](docs/superpowers/specs/2026-12-08-finance-app-design.md)
- [Implementation plans](docs/superpowers/plans/)
- [Roadmap](docs/ROADMAP.md)

## License

All rights reserved — license to be decided. The source is public for viewing only;
no license is granted to use, copy, modify or distribute it. Third-party components keep
their own licenses (see [REGISTRY.md](REGISTRY.md)).
