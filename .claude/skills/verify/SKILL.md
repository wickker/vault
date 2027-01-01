---
name: verify
description: Drive the Vault Go API the way its React frontend does, against a throwaway Postgres and real Clerk dev-instance tokens, and capture evidence. Use it to prove a backend change works before you call it done or open a PR. Two journeys cover what needs the real binary, Clerk and Postgres: the azp check, and one end-to-end pass through categories, items, records, record types, the wrapped key bundle and cross-user isolation. The business rules are Go tests (`make test-db`).
---

# Verify Vault

Vault is an HTTP API. The frontend in `../vaultfrontend` calls it with axios at `<base>/protected/...` and sends `Authorization: Bearer <Clerk session JWT>`. You can see this in `vaultfrontend/src/services/index.ts`. The scripts in `.claude/skills/verify/scripts/` make the same calls with real Clerk tokens for two test users. The API runs against a Postgres container that the scripts create and delete. You can run each script from any directory.

The scripts protect production in three ways:

- The API runs from `.verify/state/run/`, which has no `.env` and no `openapi/` folder, because the binary embeds its spec. The Neon `DATABASE_URL` never reaches the process.
- The scripts read only `CLERK_SECRET_KEY` from `.env`. They stop if the key does not start with `sk_test_`, which marks a Clerk dev instance. Never print the key.
- The API gets no `ENCRYPTION_KEY`. The server holds no key that can read user data.

Only one instance can run, because `main.go` hard-codes port 9000. If a process that `up.sh` did not start holds the port, `up.sh` stops. That process can be the owner's `go run main.go`. Do not kill it. Ask the owner.

## Launch

```bash
.claude/skills/verify/scripts/up.sh
```

`up.sh` does these steps in order:

1. Removes any old `vault-verify-pg` container and starts a new `postgres:17` container on port 55432. It pulls `postgres:17` only when `docker image inspect` finds no local copy.
2. Waits until the image finishes its first-start setup.
3. Applies every `db/schemas/v*.sql` file in order, and stops on the first SQL error.
4. Builds the repo with `go build` and starts the binary with the test environment.
5. Waits until `GET /` returns 200.
6. Creates the two Clerk test users if they do not exist.

The instance is ready when `up.sh` prints `up: api=http://localhost:9000 pid=... evidence=<dir>`. `up.sh` takes 5 to 7 seconds, with no pull. The first run also downloads the Postgres image.

After you change Go code, run `down.sh` and then `up.sh` to rebuild. `doctor.sh` reports a stale binary.

## Doctor

```bash
.claude/skills/verify/scripts/doctor.sh
```

`doctor.sh` changes no app data. It creates the two Clerk test users if they are missing, and it adds its one API call to `calls.log`. It checks these conditions:

- The recorded process is alive and owns port 9000.
- `GET /` returns 200.
- Postgres answers, and the schema is applied.
- No `.go` file is newer than the binary.
- The Clerk dev key works, and both test users exist.
- A `good` token gets 200 on `GET /categories`.

Run it first when anything looks wrong. Drive the instance only when it exits with 0.

## Drive

`token.sh` prints a token for user `a` or user `b`:

```bash
.claude/skills/verify/scripts/token.sh ensure-users
.claude/skills/verify/scripts/token.sh a good
```

The first command prints both user IDs. The second prints a JWT for user A. A Clerk session JWT expires after 60 seconds. `token.sh` saves each minted JWT with its mint time in `.verify/state/clerk/jwt-<user>-<variant>` and reuses it for 50 seconds, then mints a new one. This holds for `missing` too. `down.sh` deletes the cache. `api.sh` calls `token.sh` for you, so a full journey run mints about one token per user and variant a minute, not one per call.

| Variant | `azp` claim | Source |
| --- | --- | --- |
| `good` | `http://localhost:5173`, the value of `FRONTEND_ORIGINS` | Frontend API ticket sign-in with that `Origin` header, as a browser does |
| `wrong` | `https://evil.example` | The same sign-in with a different `Origin` header |
| `prefix` | `http://localhost`, a substring of the allowed origin | The same sign-in |
| `missing` | No `azp` claim | Backend API `POST /v1/sessions`, then `POST /v1/sessions/<id>/tokens` |

The test users live in the Clerk dev instance and have no password:

- User A is `vault-verify-a+clerk_test@example.com`.
- User B is `vault-verify-b+clerk_test@example.com`.

`api.sh` calls the API as one user:

```bash
S=.claude/skills/verify/scripts
$S/api.sh a good POST /categories '{"name":"c","color":"#fff","enc_version":2}'
$S/api.sh a good GET '/items?order_by=name_asc'
$S/api.sh b good GET '/records?itemId=1'
$S/api.sh none - GET /categories
```

The syntax is `api.sh <a|b|none> <variant> METHOD PATH [JSON]`. It prints the status code and the body on one line, for example `201 {"color":"#fff","enc_version":2,"id":1,"name":"c"}`. It also adds the call to `<evidence>/calls.log`. With `none`, the call has no `Authorization` header. `PATH` is the path from `openapi/openapi.yaml` without the `/protected` prefix. That file lists every route and its parameters.

The business rules (user scoping, soft deletes, rows stored as sent, the version 1 block, the category 409, cascade deletes, the key bundle and verifier rules) are proved by Go tests in `services/*_db_test.go`. They call `VaultService` against a real Postgres, with no Clerk, and run with `make test-db` in about 5 s, container start included. Run them before the journeys. The journeys prove only what the Go tests can't reach.

Two journeys run against the instance that `up.sh` started. Each one writes its own evidence file and exits with 0 when every check passes. Run them in this order, on a fresh `up.sh`:

```bash
$S/journeys/auth.sh
$S/journeys/smoke.sh
```

`auth.sh` sends each token variant and checks the status code: a good token, no header, a garbage token, and tokens with a missing, wrong or substring `azp`. `smoke.sh` drives user A through what the frontend does in a session, with real tokens: it creates a key bundle, sets the verifier, tries a wrong one and replaces the password copy, then creates, reads, updates and deletes a category, an item and a record, and does the same for a record type, which B is refused before A deletes it. In between, A points a record at the type and checks what a sent, missing and null `record_type_id` do, that a hard delete of the used type fails on the foreign key, and that the record keeps the type after the delete. It reads the stored record value after the create and the update, and the stored category and item names after their updates, compares them with the strings it sent, and checks `deleted_at`. User B, with its own token, then tries to read and delete A's record, lists its own categories, and tries to read A's bundle. The journey also checks what only the HTTP layer decides: the OpenAPI `400 {"message":"invalid request"}` on bad bodies, `404 {"message":"not found"}` on an unknown path, the `X-Request-Id` header, the version 1 write 409, and that `server.log` holds none of the strings sent and carries the user ID on the 403 line. `smoke.sh` needs a fresh database, because it expects user A to have no key bundle at the start, so run `down.sh` and `up.sh` before a second run.

To check side effects, query the database. Record values must equal what the client sent, and deletes must set `deleted_at`:

```bash
docker exec vault-verify-pg psql -U vault -d vault -c 'select id, name, left(value,16), deleted_at from records'
```

## Evidence

Each run writes to `.verify/evidence/<timestamp>/`. Git ignores this folder, and `down.sh` keeps it. The folder holds these files:

- `server.log` is the API's own log. Search it for any secret value that you sent.
- `calls.log` has every API call with its status code and body.
- `auth.txt` and `smoke.txt` have the result of each journey that ran.

Follow these rules for proof:

- Call the API through `api.sh` with real Clerk tokens. Do not use test-only endpoints, call service functions directly, or write JWTs by hand.
- Record the action and the result. Show the status code and the body, then read the data a second time. Use the owner's API read or the database row.
- Check side effects as well as status codes. The row must not have `deleted_at` set by mistake. The stored value must equal the string that you sent, because the server neither encrypts nor decrypts. `server.log` must not contain secret values.
- In a PR, quote lines from the evidence files. Do not summarize them in your own words.

## Cleanup

```bash
.claude/skills/verify/scripts/down.sh
```

`down.sh` stops only the process that `up.sh` recorded. It removes only the `vault-verify-pg` container and deletes `.verify/state/`. Then it prints the path of the evidence folder, which it keeps.

The Clerk test users stay, because the next run uses them again. To delete them, use **Users** in the Clerk dashboard or call `DELETE /v1/users/<id>` on the Backend API.

## Feature map

`features/README.md` lists each user-facing feature. Each feature file gives the steps to drive it and the result that proves it works. When you change a feature, drive its file. When you add a feature, add a file.

## Known baseline

Keep this section true. A PR that changes the result of a journey also updates this section. `.github/scripts/check-docs.sh` does not check this section. It asks for a feature file when a PR changes the auth code, a service, a query, the spec or a schema, and for this file when a PR changes a script under `scripts/`.

`services/*_db_test.go` proves the business rules (`make test-db`, 23 `TestDB*` tests, about 5 s with the container start), and `smoke.sh` keeps what needs the real binary, Clerk or the HTTP layer. Each feature file names the test or journey step that proves each rule. The two journeys, in this order, on a fresh `up.sh`:

- `journeys/auth.sh` passes. A good token gets 200. No header, a garbage bearer, and tokens with no `azp`, `azp=http://localhost` or `azp=https://evil.example` get 401.
- `journeys/smoke.sh` passes. User A creates a key bundle, and its `user_keys` row equals the sent bytes. `PUT /keys/verifier` gets 204, a wrong verifier on `PUT /keys/password` gets `403 {"message":"forbidden"}`, and the right one gets 200 with the recovery copy unchanged. A then creates, reads, updates and deletes a category, an item and a record. Each create echoes the name or value sent. The stored record value equals the string sent after the create and the update, and the stored category name and color and item name equal what the updates sent. A seeded version 1 item reads back with a version 1 and a version 2 record, and `deleted_at` is set on the three deleted rows. A also creates, updates, lists and deletes a record type, whose row equals the strings sent. While it is live, B gets an empty list and `404 {"message":"not found"}` on `PUT` and `DELETE`. A record that A creates with the type returns it in `record_type`, still returns it after an update without `record_type_id`, and returns null after one that sends null. The list counts 1 record for the type, and a hard `DELETE` of its row fails on the foreign key. After the soft delete, an update that sends the deleted type gets 200 and a new record with it gets 404. User B, with its own token, gets `404 {"message":"not found"}` on A's records, none of A's categories in its own list, and no bundle on `GET /keys`, even after four `POST /keys` bodies that each get `400 {"message":"invalid request"}`, and A's record is unchanged. Bad bodies get `400 {"message":"invalid request"}`, a malformed body also carries a UUID in `X-Request-Id`, an unknown path gets `404 {"message":"not found"}`, and a version 1 `POST /categories` gets `409 {"message":"This version of Vault is out of date. Reload the app."}` and writes no row. `server.log` holds none of the 30 strings the journey sent, which include both forms of the verifier's SHA-256, and the one 403 line carries A's user ID.

`GET /migration/status` returns `404 {"message":"not found"}`. The version 1 write block stays: `services/encversion_db_test.go` proves it for create and update on categories, items, records and record types, and `smoke.sh` drives one live `POST /categories`.

The two journeys take about 10 s together on an 8-core Mac. They make 63 protected calls. With 44 calls they made one `GET /v1/jwks` and no user lookup (`features/auth.md` says how to count them). The median server time per protected call is about 1.1 ms. The first call of a run also waits for the key fetch, 65 to 98 ms. The time, call count and server times were measured on 2027-01-01, and the Clerk calls on 2026-12-09.
