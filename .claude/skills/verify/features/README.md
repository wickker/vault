# Vault API verification map

This folder lists what the Vault frontend, and so its users, can do through the API. Read this page first. Then follow the feature file that matches your change.

## Baseline preconditions

Every feature file assumes this state:

- `scripts/up.sh` ran, and `scripts/doctor.sh` exits with 0.
- The database is new. `up.sh` creates a new `vault-verify-pg` container on each run, so IDs start at 1.
- Clerk test users A and B exist. `scripts/token.sh ensure-users` creates them.

Never drive an API on port 9000 that `up.sh` did not start.

## Driving conventions

- Send every call through `scripts/api.sh <a|b|none> <variant> METHOD PATH [JSON]`. Use the `good` variant unless the feature is about tokens.
- Use the paths from `openapi/openapi.yaml` without the `/protected` prefix.
- Use the IDs that your own setup calls return. Do not reuse IDs from an earlier run.

## Proof and skip reporting

- A proof has two parts. The first part is the call line from `calls.log`. The second part is a read that changes nothing, such as the owner reading the data again or a query on the row with `docker exec vault-verify-pg psql`.
- For a change to data, show the stored row. A soft delete sets `deleted_at`. A record value equals the string that you sent, because the browser encrypts it and the server stores it as sent.
- Search `server.log` for every value that you sent as a secret.
- If you cannot drive a path, report the command that you tried and the missing precondition. Do not report the path as verified through a different path.

## How each rule is proved

- The business rules (scoping, soft deletes, stored as sent, the version 1 block, the key bundle and verifier rules) are proved by Go tests in `services/*_db_test.go`. They call `VaultService` against a real Postgres. Run them with `make test-db`, about 5 s with the container start.
- `scripts/journeys/auth.sh` proves the Clerk side: every token variant against the real binary.
- `scripts/journeys/smoke.sh` proves the wiring in one pass with real tokens for both users: the OpenAPI validator, error bodies, `X-Request-Id`, what the real binary stores, and what its log holds.
- Each feature file names the test or journey step that proves each sub-feature.

## Feature entry contract

Each feature file starts with a title and one paragraph about what the user sees. Then it has these four sections, in this order: `Sub-features`, `How to get to it (user POV)`, `Driving it with api.sh`, and `Gotchas`.

## Features

- [Authentication](./auth.md) covers which tokens the API accepts, including the `azp` checks.
- [Cross-user isolation](./cross-user-isolation.md) covers how user B cannot see or change user A's data.
- [Categories](./categories.md) covers create, list, update, and delete.
- [Items](./items.md) covers create, list with search, filter, and sort, update, and delete. Deleting an item also deletes its records.
- [Records](./records.md) covers the secrets: create, read, update, and delete. Categories, items, and records each have an `enc_version`: 2 for names and values that the browser encrypted, and 1 for rows from before the redesign, which the API returns as stored and no longer writes. A record type is always version 2.
- [Record types](./record-types.md) covers the user's own types: create, list, update, and delete.
- [Key bundle](./keys.md) covers storing and reading the wrapped vault keys, the bundle format that the frontend must send, and the verifier that gates key replacement.
