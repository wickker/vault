# Vault

The Go REST API behind Vault, a personal password and secrets manager.

## Stack

- Go 1.23, Gin, PostgreSQL through pgx v5
- oapi-codegen for the strict server and the models, sqlc for queries
- Clerk for auth, zerolog for logs
- Listens on `:9000`. `GET /` is the health check.

## Layout

- `openapi/openapi.yaml`: the API contract. `main.go` prefixes every path with `/protected` at runtime, so the spec leaves the prefix out.
- `services/`: one file per resource, such as `categories.go`, `items.go` and `records.go`. `VaultService` and its `caller` helper are in `service.go`, and the pgtype helpers are in `pgtypes.go`. `VaultService` implements `openapi.StrictServerInterface`.
- `db/schemas/`: migrations `vN.sql`, applied in order by hand with `psql`. Add a new `vN.sql` and don't edit old ones.
- `db/queries/`: sqlc query files. `db/sqlc/` is generated.
- `middleware/`: CORS, request ID and Clerk auth.
- `reqctx/`: the only owner of the context keys for the user, the request ID and the request logger. Middleware writes through it and services read through it. Never use a string context key.

## Generated code

Never edit `openapi/*.gen.go` or `db/sqlc/*`. Change the source and regenerate:

- Spec changed: `make server` and `make models`
- Queries or schemas changed: `sqlc generate`

Then run `go build ./...` to check the services still satisfy the interface.

## Rules

- Scope every query to the Clerk user. Filter by `clerk_user_id`.
- Deletes are soft. Set `deleted_at = NOW()` and filter `deleted_at IS NULL` on reads.
- The browser encrypts every name and record value (`enc_version` 2). The server stores and returns them as sent and holds no key. A write with `enc_version` 1, or none, gets 409 for every user. Never log a value.
- Handlers return typed 4XX/5XX response objects with `openapi.Error` and a nil Go error. Log with the logger from `v.caller(ctx)` and pass context as fields, such as `user_id`, `item_id` and `record_id`. Never log a value, ciphertext or a whole request.
- Start each handler with `userID, logger, err := v.caller(ctx)`. `userID` is the Clerk user ID from the verified token, and the logger already carries it as `user_id`. A failure means 401.
- Gin passes its own `*gin.Context` as the handler's context. It reads the request context only because `setupGin` sets `ContextWithFallback`, so keep that.

## Env

`.env` is gitignored. It holds `ENV`, `CLERK_SECRET_KEY`, `DATABASE_URL` and `FRONTEND_ORIGINS`. Never print or commit their values. `FRONTEND_ORIGINS` is a comma-separated list. Auth accepts a JWT only when its `azp` claim equals one entry exactly, and outside dev CORS allows the same entries.

## Run

`go run main.go`

## Test

`go test ./...` runs the unit tests. The business rules have Go tests in `services/*_db_test.go` that need a real Postgres. They skip when `TEST_DATABASE_URL` is unset.

- `make test-db` starts a throwaway `postgres:17` container, runs `go test ./...` against it and stops the container. It needs Docker.
- To use your own server, set `TEST_DATABASE_URL` to a local Postgres URL, such as `postgres://postgres:pw@localhost:5432/postgres?sslmode=disable`. `TestMain` refuses any host but `localhost`, `127.0.0.1` or `::1`. Never point it at Neon or at `.env`'s `DATABASE_URL`.
- `TestMain` applies `db/schemas/v*.sql` to a template database. Each test copies it into its own database and drops it, so tests share no rows. A new `vN.sql` needs no test change.
- Name a new database test `TestDB...` in a `*_db_test.go` file and call `newEnv(t)`. CI sets `TEST_DATABASE_URL` and fails if any test skips.
- Call `VaultService` with `e.ctx(user)`. Assert the status and body a client sees, and the rows left behind. Never assert SQL text.

## Verify

Prove each backend change with the `verify` skill in `.claude/skills/verify/SKILL.md` before you call it done. The skill runs the API against a Postgres container that it creates and deletes. It uses real Clerk dev-instance tokens for two test users. Never point verification at the Neon database. Evidence goes to `.verify/evidence/`, which is gitignored.

## Docs

- `README.md` is for people and points at the source files. Don't copy endpoints, env vars or the file tree into it. Link the file that owns them.
- `.github/scripts/check-docs.sh` runs on every PR. Run it locally before you push. When it names a doc, update that doc in the same PR. Add `Docs: none, <reason>` to the PR description only when the doc is still correct.
- When a change makes a verify journey pass or fail differently, replace the old result in the matching feature file and in the "Known baseline" in `SKILL.md`, in the same PR.
- At the end of each phase of a multi-PR plan, run `/maintain-verification-skill` and land its fixes as their own PR.

## Plans and design files

Vault is one system in two repos: this one and `../vaultfrontend`. Each repo's `.claude/settings.json` adds the other repo and the design folder to the session, so they show in the file pane.

- Plans are Markdown in `docs/plans/`, committed. A plan that touches only the frontend goes in `vaultfrontend/docs/plans/`. A plan that touches the backend, alone or with the frontend, goes in `vault/docs/plans/`. `.gitignore` keeps every file but `.md` out of `docs/`.
- A plan's HTML lives in Brain, not in either repo: `../../../Wiki/Personal/Projects/Vault/` from the repo root. `<plan>` below is the plan's file name without `.md`.
  - `<plan>-explainer.html`: the architecture, a sequence diagram per flow, and a summary and diagram of the database changes. No UI screens.
  - `<plan>-hifis.html`: every new or changed screen at 390x844, drawn with the app's own tokens, with its empty, filled, error, loading and success states. New screens keep the app's existing standards (for example, input errors sit in a fixed-height slot, so they never shift the layout).
