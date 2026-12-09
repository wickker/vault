---
name: verify
description: Drive the Vault Go API the way its React frontend does, against a throwaway Postgres and real Clerk dev-instance tokens, and capture evidence. Use it to prove a backend change works before you call it done or open a PR. It covers the azp check, cross-user isolation, CRUD on categories, items and records, browser-encrypted (version 2) rows stored as sent, the wrapped key bundle, and the version 1 write block.
---

# Verify Vault

Vault is an HTTP API. The frontend in `../vaultfrontend` calls it with axios at `<base>/protected/...` and sends `Authorization: Bearer <Clerk session JWT>`. You can see this in `vaultfrontend/src/hooks/useAxiosConfig.ts`. The scripts in `.claude/skills/verify/scripts/` make the same calls with real Clerk tokens for two test users. The API runs against a Postgres container that the scripts create and delete. You can run each script from any directory.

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

The instance is ready when `up.sh` prints `up: api=http://localhost:9000 pid=... evidence=<dir>`. `up.sh` takes 6 to 22 seconds, with no pull. The first run also downloads the Postgres image.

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

The business rules (user scoping, soft deletes, the version 1 block, the category 409, cascade deletes, the key bundle and verifier rules) also have Go tests in `services/*_db_test.go`. They call `VaultService` against a real Postgres, with no Clerk, and run with `make test-db`. The journeys below prove the same rules end to end over HTTP with real tokens.

Five journeys run a full scenario. Each one writes its own evidence file and exits with 0 when every case passes:

```bash
$S/journeys/auth.sh
$S/journeys/cross-user.sh
$S/journeys/client-encrypted.sh
$S/journeys/verifier.sh
$S/journeys/keys.sh
```

`auth.sh` sends each token variant and checks the status code. `cross-user.sh` has user B try to read and change user A's data. `keys.sh` creates, reads, and replaces key bundles as both users and compares the stored bytes with the sent ones. It needs a new database, so run it last: it leaves a bundle for each user. `client-encrypted.sh` creates version 2 categories, items, and records with random base64 names and values, and compares each stored row with the sent bytes. `verifier.sh` drives the verifier gate on `PUT /keys/password` and `PUT /keys/verifier` as both users, reads `verifier_hash` from the database, and checks the 400 and 404 error bodies. It removes both bundles at start and end, so run it before `keys.sh`.

To check side effects, query the database. Record values must equal what the client sent, and deletes must set `deleted_at`:

```bash
docker exec vault-verify-pg psql -U vault -d vault -c 'select id, name, left(value,16), deleted_at from records'
```

## Evidence

Each run writes to `.verify/evidence/<timestamp>/`. Git ignores this folder, and `down.sh` keeps it. The folder holds these files:

- `server.log` is the API's own log. Search it for any secret value that you sent.
- `calls.log` has every API call with its status code and body.
- `<journey>.txt` has the result of each journey that ran.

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

These results are from 2026-12-08, on `main` at bc27b43, which includes the removal of `ENCRYPTION_KEY` in #30. Every journey ran in one pass, in the order listed under Drive, on one fresh database, with `keys.sh` last.

On 2026-12-09, PR 4 of the backend cleanup added the JWT reuse and the local-image check above. A full run is `up.sh`, then `auth.sh`, `cross-user.sh`, `client-encrypted.sh`, `verifier.sh` and `keys.sh`, timed to the end of `keys.sh` and not counting `down.sh`. Each side ran 3 times, alternating, on the same 8-core Mac. The release branch head at 58ed93d had a median of 153.6 s (range 147.7 to 165.1 s). This branch had a median of 59.8 s (range 55.6 to 68.7 s). Every journey exited 0 on all six runs, and the status code on each of the 76 `calls.log` lines matched between each baseline and branch pair. The remaining time is the API's own work on each protected call, about 0.4 to 0.6 s for a call with a cached token while `GET /` takes 1 ms, plus a 0.9 to 1.5 s mint per user and variant each minute.

On 2026-12-09, PR 3 of the backend cleanup removed `GET /migration/status`, `journeys/migration.sh` and `journeys/default-category.sh`. `GET /migration/status` now returns `404 {"message":"not found"}`. The version 1 write block stays. `services/encversion_db_test.go` proves it, against a real Postgres, for create and update on categories, items and records, and that no row changes, and `journeys/client-encrypted.sh` drives one live case, a `POST /categories`. The five journeys below ran on this branch and gave the same results as on 2026-12-08. They gave the same results again at e1047ec, the end of phase 1.

- `journeys/auth.sh` passes. Tokens with no `azp`, `azp=http://localhost` or `azp=https://evil.example` get 401.
- `journeys/cross-user.sh` passes. Every call by user B on user A's IDs, sent as version 2, gets `404 {"message":"not found"}`, and A's data is unchanged. A's stored record value equals the string A sent.
- `journeys/keys.sh` passes. Each user's `user_keys` row equals the bytes that user sent, bodies equal the sent bundle plus `has_verifier: false`, a second `POST /keys` gets 409, and user B gets 404 on `GET /keys` and `PUT /keys/password` until B creates a bundle.
- `journeys/verifier.sh` passes. A bundle created with a verifier reads `has_verifier: true` with no hash field, and its `verifier_hash` is the SHA-256 of the sent bytes. A wrong, missing or other-user verifier on `PUT /keys/password` gets `403 {"message":"forbidden"}` and leaves `GET /keys` and the row byte for byte the same. The right one gets 200 and stores the new salt and password copy. On a bundle with no verifier, `PUT /keys/password` with none gets 200 and `has_verifier` stays false, `PUT /keys/verifier` gets 204, the same verifier again gets 204 and leaves the hash unchanged, a different one gets `409 {"message":"verifier already set"}` and leaves it unchanged, and then none gets 403 and the set one gets 200. A second bundle with no verifier takes one from `PUT /keys/password` (200, `has_verifier: true`). User B gets 404 before it has a bundle and never changes A's `verifier_hash`. A malformed body gets `400 {"message":"invalid request"}` with an `X-Request-Id` header, an unknown path gets `404 {"message":"not found"}`, and a 31-byte verifier, an extra field on `PUT /keys/verifier`, or `has_verifier` in a `POST /keys` body gets `400 {"message":"invalid request"}`. `server.log` holds no verifier or hash, and each 403 line carries a user ID.
- `journeys/client-encrypted.sh` passes. Each version 2 name and value in the database equals the sent string byte for byte, reads return it unchanged, `search_phrase` returns version 2 items whatever the phrase, and a version 1 `POST /categories`, sent with a name over 255 characters, gets `409 {"message":"This version of Vault is out of date. Reload the app."}` and writes no row. A version 1 item and record that the journey seeds with `psql` read back as stored, with `enc_version` 1. The `PUT` that sends version 2 moves the seeded record to version 2.
