# PersonalFinance

A personal/household finance web app that pulls bank and card transactions from
[Plaid](https://plaid.com), categorizes them, and keeps money going out steady and
predictable: a monthly budget (spend goal) per category, savings goals for specific
things (a trip, a present), and views that show how actual outflow tracks against both.

It is built on [Laravel for Go](https://laravel.com/go/docs) (0.x beta) and follows the
framework's documented conventions closely, so the codebase also serves as an example
of idiomatic Laravel Go.

> **Status:** early development. The app currently contains the generated starter,
> switched to SQLite with UUIDv7 user keys.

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

```shell
cd apps/web
cp .env.example .env          # then fill in APP_KEY and the PLAID_* values
laravel key:generate          # if APP_KEY is empty
npm install
laravel migrate
laravel dev                   # web server, queue worker and Vite
```

In another terminal:

```shell
laravel schedule:work         # runs scheduled tasks (e.g. Plaid sync) every minute
laravel user:create           # create the first account and its user group (prompts for anything not passed as --name/--email/--password)
```

Tests: `go test ./...` (SQLite in memory). Front end checks: `npm run check` and
`npm run build`.

## Plaid: Sandbox first

> **Warning:** the Plaid Trial plan allows **10 Production Items, ever**. Removing an
> Item does not free its slot. Keep `PLAID_ENV=sandbox` for all development and
> testing; switch to `production` only when you deliberately link a real account.

## Documentation

- [Design spec](docs/superpowers/specs/2026-12-08-finance-app-design.md)
- [Implementation plans](docs/superpowers/plans/)
- [Roadmap](docs/ROADMAP.md)

## License

All rights reserved — license to be decided. The source is public for viewing only;
no license is granted to use, copy, modify or distribute it. Third-party components keep
their own licenses (see [REGISTRY.md](REGISTRY.md)).
