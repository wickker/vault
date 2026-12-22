# Vault

The Go REST API behind Vault, a password and secrets manager. Users sign in with Clerk. Each user stores records under items, and groups items into categories. A record is a name and a value. The browser encrypts names and values before they reach the API, and the API stores them as sent.

This README covers setup and the everyday commands. The facts themselves live in the code, so this file points there instead of copying them:

| For | Read |
| --- | --- |
| Endpoints, request and response shapes | `openapi/openapi.yaml` |
| Environment variables and defaults | `config/config.go` |
| Database schema | `db/schemas/v*.sql`, applied in order |
| Code layout and coding rules | `CLAUDE.md` |
| How to verify a change end to end | `.claude/skills/verify/SKILL.md` |

## Prerequisites

- Go, at the version in `go.mod`
- A PostgreSQL database
- A Clerk application
- Docker, for `make test-db` and verification

## Setup

1. Install dependencies: `go mod download`
2. Create `.env` in the repo root. It is gitignored. The keys come from `config/config.go`:

   ```env
   ENV=dev
   CLERK_SECRET_KEY=your_clerk_secret_key
   DATABASE_URL=your_db_url
   FRONTEND_ORIGINS=http://localhost:5173
   ```

   `FRONTEND_ORIGINS` is a comma-separated list. A Clerk token is accepted only when its `azp` claim names one of these origins.

3. Apply every migration, in order:

   ```bash
   for f in db/schemas/v*.sql; do psql "$DATABASE_URL" -v ON_ERROR_STOP=1 -f "$f" || break; done
   ```

## Run

```bash
go run main.go
```

The API listens on `:9000`. `GET /` is the health check. Every other route is the path in `openapi/openapi.yaml` with a `/protected` prefix, and needs `Authorization: Bearer <Clerk session token>`.

## Change the code

- Spec changed: `make server` and `make models`
- Queries or schemas changed: `sqlc generate`
- Then `go build ./...`

Never edit `openapi/*.gen.go` or `db/sqlc/*` by hand.

## Test

```bash
go test ./...   # the database tests skip
make test-db    # starts a postgres:17 container and runs every test, needs Docker
```

`CLAUDE.md` explains `TEST_DATABASE_URL` and how to write a database test.

## Verify a change

```bash
.claude/skills/verify/scripts/up.sh
.claude/skills/verify/scripts/journeys/auth.sh
.claude/skills/verify/scripts/journeys/smoke.sh
.claude/skills/verify/scripts/down.sh
```

These scripts start the API against a Postgres container that they create and delete. They use real tokens from a Clerk dev instance, so `CLERK_SECRET_KEY` in `.env` must start with `sk_test_`. They never use `DATABASE_URL`. `SKILL.md` covers the rest, and evidence goes to `.verify/evidence/`.

## Keep the docs current

Pull requests run `.github/scripts/check-docs.sh`. The check fails when a PR changes code that a doc describes and leaves that doc unchanged. The failure message names the doc to update. When no doc change is needed, add a line `Docs: none, <reason>` to the PR description.
