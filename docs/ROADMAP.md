# PersonalFinance Roadmap

Not planned yet — captured so v1 doesn't paint us into a corner. v1 = the base web app
described in `docs/superpowers/specs/2026-12-08-finance-app-design.md`.

## User groups and sharing (non-essential)

- [ ] Per-account permissions between users:
  - [ ] Read + categorize all accounts
  - [ ] See only specific accounts
  - [ ] "For my eyes only" — hide individual transactions from other users
- [x] ~~Invite flow for a second member~~ (moved into v1: invitations)
- [ ] Multi-group membership with a group switcher (e.g. an accountant serving several
      groups) — drop the one-group-per-user constraint
- [ ] More roles (e.g. accountant: read-only/categorize, no linking or removal)
- [ ] Leave a group: user gets a new group of one, takes their own accounts and history;
      shared categories/budgets are copied, not moved
- [ ] Group kinds — "family" as the main group type when integrating with My Family Book

## Social login

- [ ] Sign in / accept an invitation with Google, Facebook (Meta) or GitHub
- [ ] Link/unlink social identities to an existing account (invitations still required —
      no open sign-up)

## Non-Plaid accounts — statement import

Backup path if Plaid stops working, and for accounts kept off Plaid (candidates: Cash App,
PayPal, Chime, Discover; Plaid possibly limited to Sullivan Bank depending on Trial slots).

- [ ] Upload a statement (CSV/OFX/QFX first; PDF later)
- [ ] Parse into transactions on a manual account, dedupe against existing rows
- [ ] Store the original document encrypted at rest for later retrieval/download

## Savings and income

- [ ] Savings goal progress driven by a dedicated account's real balance (approach C)
- [ ] Goal priorities, and smart recommendations for contributions and withdrawals
      (instead of the default even split)
- [ ] Income streams: detect recurring income from transactions (payer, cadence,
      expected next deposit) and project it

## Receipts

- [ ] Mobile app — **React Native (Expo)**, after the web app is done — to photograph receipts
- [ ] Itemize a receipt and split one transaction across categories / people
- [ ] Match receipts to imported transactions
- [ ] JSON API for the mobile app (domain logic already lives outside handlers)

- [ ] Pull itemized purchases from Walmart / Costco / Sam's (order history, emailed
      receipts, or exports — no public APIs; research needed) and verify against the
      bank transaction
- [ ] Remember items (product catalog per user group) for future matching and reports

## Agents and automation

- [ ] MCP server over the finance data, with two trust levels:
  - [ ] Trusted agents (e.g. Claude) — broad read, can categorize/split
  - [ ] Untrusted agents (e.g. open-weight models running workflows) — narrow,
        explicitly scoped data only (per-tool scopes, redaction, no secrets ever)
- [ ] Agentic workflows (categorization help, anomaly alerts, statement parsing)
- [ ] Trigger workflows from the owner's inbox/triage assistant (e.g. a bill email
      arrives → workflow runs) — discuss as a feature later

## Security

- [ ] Two-factor authentication (TOTP and/or passkeys) — high priority for finance data
- [ ] Security audit log (logins, invites, links/removals, permission changes)
- [ ] Active sessions/devices list with remote logout
- [ ] Encrypted, off-machine database backups (with deployment)

Follow-ups from the 2026-12-09 security audit (no critical/high findings):

- [ ] **Medium:** login throttle is per email + IP only — add a per-email limiter
      (independent of IP) and a per-IP limiter across emails; trust the Tailscale proxy
      (`m.Proxies`) so `r.IP()` is the real client and one IP can't lock the owner out
- [ ] **Medium (before deployment):** production checklist in README (`APP_ENV=production`,
      `APP_DEBUG=false`, `SESSION_SECURE_COOKIE=always`, `SESSION_ENCRYPT=true`, trusted
      proxies, `chmod 600 .env`) and refuse to serve on an https `APP_URL` with debug/local
- [ ] **Medium (before Funnel):** webhook key fetches — negative-cache unknown `kid`s,
      singleflight + global limiter, cap `kid` length, refresh null-expired cached keys
- [ ] **Low:** invite form reveals that an email has an account in another group — use a
      neutral message
- [ ] **Low:** invite token in plaintext session flash (`SESSION_ENCRYPT=false`) and in the
      logged request path — encrypt sessions; move the token out of the URL path
- [ ] **Low:** remember-me cookie lasts 400 days — drop it or shorten to ~30 days
- [ ] **Low:** `.env` is 0644 and SQLite 0600 is a manual step — document/check at boot
- [ ] **Low:** remove `GET /api/version`; close the default open CORS on `api/*`
- [ ] **Low:** reject replayed webhook JWTs within the 5-minute window (cache token hash)
- [ ] **Low:** rate-limit `/plaid/*` POSTs per user and `/invitations/accept/*` per IP
- [ ] **Low:** repo hardening — protect `main`, enable CodeQL, non-provider secret patterns,
      pin govulncheck, weekly scheduled govulncheck + npm audit
- [ ] **Low:** REGISTRY.md — add air (GPL-3.0, dev-only), concurrently, laravel-vite-plugin,
      TypeScript, @vitejs/plugin-react, @inertiajs/vite, @tailwindcss/vite
- [ ] **Low:** don't wrap Plaid decode errors with `%w`; don't show env var names to
      members in "Plaid is not configured" messages
- [ ] **Low:** remove `user:create --password` (shell history / `ps`)
- [ ] **Low:** owner-only or confirmed removal of bank connections when Production slots
      are at stake
- [ ] Add the audit's probe tests (other-group IDs in other UUID spellings, hostile IDs,
      out-of-range pages, members scoping, token never in pages) — see
      `.dev/chat/2026-12-09-security-audit.md` in the workspace

## Deployment

- [ ] Run on the Proxmox server (container/VM)
- [ ] Tailscale: app on tailnet via `tailscale serve`; only `/api/webhooks/plaid` public via Funnel
- [ ] Switch Plaid to webhooks (set `PLAID_WEBHOOK_URL`), keep polling as fallback
- [ ] Postgres instead of SQLite
- [ ] Docker setup (dev container and/or production image)

## Later

- [ ] Integrate with "My Family Book" as a companion service (decoupled for now)
- [ ] Choose a license (currently none / all rights reserved) or move to closed source
