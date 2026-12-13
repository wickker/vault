# Vault backend cleanup plan

## Status: done 2026-12-13

## What changes

The backend gets easier to change and faster to prove. There are no new features.

- CI runs build, vet, tests, lint and a generated-code drift check on every PR. `main` requires CI to pass.
- The version 1 migration path goes: `GET /migration/status`, its query, two verify journeys and the frontend migration screen. The 409 for version 1 writes stays (see [Decisions](#decisions)).
- Verify reuses Clerk tokens. The business rules move into Go tests against a throwaway Postgres. The Clerk journeys shrink to auth plus one end-to-end smoke run.
- `main.go` uses the embedded spec and exits on startup errors. Context values get typed keys. One helper replaces the opening lines of every handler. The `utils` package moves into `services`.
- CORS reads `FRONTEND_ORIGINS` the same way auth does, so a space or trailing comma can't crash startup.
- Auth stops calling Clerk on every request: it caches Clerk's signing keys and takes the user ID from the verified token.

Item search, category filter and `order_by` on `GET /items` stay, at the owner's request.

## Branches and release

Every PR targets `release/be-cleanup` in its repo, never `main`. Both release branches start from `main` on 2026-12-09. Nothing deploys until the release PRs merge, after every PR below is merged and verified.

1. R-FE: `release/be-cleanup` into `main` in vaultfrontend. Sevalla deploys it.
2. Check production: the live frontend unlocks to the dashboard and makes no request to `/migration/status`.
3. R-BE: `release/be-cleanup` into `main` in vault. Railway deploys it.

R-FE lands first. If the backend went first, the live frontend would call `GET /migration/status` after PR 3 removed it. Each release merge is a deploy, so each waits for the owner's go.

Released:

- R-FE: [wickker/vaultfrontend#38](https://github.com/wickker/vaultfrontend/pull/38), merged 2026-12-09. Production served the new bundle about 100 s later. Signed in, it unlocked to the dashboard and called only `/keys`, `/items` and `/categories`, never `/migration/status`.
- R-BE: [wickker/vault#51](https://github.com/wickker/vault/pull/51), merged 2026-12-13. Railway deployed it in about 60 s. `GET /` returns 200, `/protected/migration/status` returns 404, a preflight from the live frontend gets 204 and one from another origin gets 403. Signed in, keys, items and categories all returned 200. [wickker/vault#40](https://github.com/wickker/vault/issues/40) closed with the merge.
- Both `release/be-cleanup` branches were deleted after the releases.

## Landing order and dependencies

| PR | Repo | Title | Waits for |
| --- | --- | --- | --- |
| 1 | vault | `ci: build, vet, test, lint and codegen drift on every PR` | nothing |
| 2 | vaultfrontend | `chore(migration): remove the version 1 migration screen` | nothing |
| 3 | vault | `chore(migration): remove GET /migration/status` | 2 merged into the frontend release branch |
| 4 | vault | `perf(verify): reuse Clerk tokens, skip the image pull` | 3 |
| 5 | vault | `fix(server): embed the spec and exit on startup errors` | 4 |
| S1 | vault | `docs(verify): end-of-phase sync` (`/maintain-verification-skill`) | 1 to 5 |
| 6 | vault | `refactor(services): typed context keys and one caller helper` | S1 |
| 7 | vault | `test(services): business rules against a real Postgres` | 1, 6 |
| 8 | vault | `test(verify): shrink the journeys to auth and one smoke run` | 7 |
| 5c | vault | `fix(cors): parse FRONTEND_ORIGINS like auth does` | 8 |
| 5b | vault | `perf(auth): cache Clerk's signing keys, drop the per-request user lookup` | 5c |
| S2 | vault | `docs(verify): end-of-phase sync` (`/maintain-verification-skill`) | 6 to 8, 5c, 5b |
| R-FE | vaultfrontend | `release: backend cleanup` | 2 |
| R-BE | vault | `release: backend cleanup` | S2, and R-FE live |

Each PR branches from its repo's `release/be-cleanup` once the PRs it waits for have merged there. PRs 1 and 2 are independent and can open together. Each later vault PR waits for the one before it, because they share `SKILL.md`, `up.sh`, `main.go` or `services/`.

Phase 1 is PRs 1 to 5. Phase 2 is PRs 6 to 8, then 5c and 5b. The owner added 5b and 5c on 2026-12-09, after phase 1 measured Clerk's per-request calls and S1 found the CORS crash. They keep their numbers from that discussion but land after PR 8, because PR 6 reshaped the middleware they change and both share `middleware/`. Each phase ends with a sync PR, as `CLAUDE.md` asks. A sync with no findings lands no PR.

Review-gated: PR 2 changes what a user sees, so it waits for the owner's review before merge.

## Owner tasks outside the PRs

- [ ] After PR 1 merges, turn on branch protection for `main` in `wickker/vault`, with the CI jobs `build`, `vet`, `test`, `lint` and `codegen-drift`, plus `docs-check`, as required checks. Claude can do this with `gh api` on your yes.
- [x] Say go for each release merge (R-FE, then R-BE), because each one deploys.

## PR 1: CI on every PR

Merged as [wickker/vault#34](https://github.com/wickker/vault/pull/34) on 2026-12-09. Verifier: PASS at f26307f.

- [x] Depends on: nothing.
- [x] Files: `.github/workflows/ci.yml` (new), `.golangci.yml` (new).
- [x] Change: one workflow on `pull_request` and on push to `main`. It runs `go build ./...`, `go vet ./...`, `go test ./...` and `golangci-lint run`, with the generated files excluded. A drift job runs `make server`, `make models` and `sqlc generate`, then fails if `git status --porcelain` shows any changed or new file.
- [x] Result: every PR shows a CI check next to `docs-check`.
- [x] Unit: `golangci-lint run` passes locally with the new config.
- [x] Live: the PR's own CI run is green. Two throwaway commits on the PR branch, dropped before merge, prove the jobs can fail. A changed `description` in `openapi.yaml` with no regeneration fails the drift job. A flipped assertion in `middleware/auth_test.go` fails the test job. Pass: one red run for each, then green after the drop.
- [x] Perf: none, no runtime path. Record the job's wall time in the PR body.

## PR 2: remove the frontend migration screen (vaultfrontend)

Merged as [wickker/vaultfrontend#37](https://github.com/wickker/vaultfrontend/pull/37) on 2026-12-09, after the owner asked for review and merge. Verifier: PASS+NOTES at 851a43d; a later docs-only commit fixed its note.

- [x] Depends on: nothing.
- [x] Files: `src/components/Keys/Migration/` (delete), `src/hooks/queries/useMigration.ts` (delete), `src/utils/functions/migration.ts` and its test (delete), `src/@types/migration.ts` (delete), `src/App.tsx` (drop the `MIGRATE` route), `src/components/commons/KeysRequired/index.tsx` (drop `MigrationGate`), `src/services/index.ts` (drop the status call), `src/utils/constants/queryKeys.ts`, the route constant, and the frontend verify skill's matching feature file.
- [x] Change: unlocking goes straight to the app. Nothing calls `GET /migration/status`.
- [x] Result: the owner unlocks and lands on the dashboard, the same as today for an account with only version 2 rows.
- [x] Unit: the frontend test suite and type check pass.
- [x] Live: the frontend verify skill unlocks test user A with version 2 data. Pass: the dashboard shows A's items, the network log has no request to `/migration/status`, and `/migrate` shows the app's unknown-route screen.
- [x] Perf: none, removal only.
- [x] Review: the owner reviews before merge.

## PR 3: remove `GET /migration/status`

Merged as [wickker/vault#35](https://github.com/wickker/vault/pull/35) on 2026-12-09. Verifier: PASS at 105d26d.

- [x] Depends on: PR 2 merged into the frontend release branch. R-FE must be live before R-BE merges.
- [x] Files: `openapi/openapi.yaml`, `openapi/*.gen.go` (regenerated), `db/queries/migration.sql` (delete), `db/sqlc/migration.sql.go` (regenerated away), `services/migration.go` (delete; `staleClientMessage` moves to the file that holds `VaultService`), `services/migration_test.go` (renamed to `services/stale_client_test.go`, unchanged otherwise), `.claude/skills/verify/scripts/journeys/migration.sh` and `default-category.sh` (delete), `.claude/skills/verify/features/migration.md` (delete), `features/README.md`, `SKILL.md`.
- [x] Change: the route, its query and its two journeys go. The 409 for version 1 writes stays.
- [x] Result: `GET /migration/status` returns `404 {"message":"not found"}`. Version 1 writes still return the stale-client 409.
- [x] Unit: `go test ./...` passes, including the version 1 block test.
- [x] Live: `up.sh`, then `auth.sh`, `cross-user.sh`, `client-encrypted.sh`, `verifier.sh` and `keys.sh` in that order. Pass: every journey exits 0. Then `api.sh a good GET /migration/status` prints `404 {"message":"not found"}`, and `api.sh a good POST /categories '{"name":"c","color":"#fff","enc_version":1}'` prints the stale-client 409 and writes no row.
- [x] Perf: none, removal only.

## PR 4: faster verify

Merged as [wickker/vault#37](https://github.com/wickker/vault/pull/37) on 2026-12-09. Verifier: PASS+NOTES at 36f7e57. Full run median 152.1 s on the base and 54.6 s on the head, 3 alternating runs each. The remaining time is Clerk's `user.Get` and key fetch on every protected request.

- [x] Depends on: PR 3.
- [x] Files: `.claude/skills/verify/scripts/token.sh`, `up.sh`, `SKILL.md`.
- [x] Change: `token.sh` caches each user and variant's JWT with the time it was minted, and reuses it for 50 s. `up.sh` pulls `postgres:17` only when `docker image inspect` finds no local copy.
- [x] Result: a full journey run takes a fraction of today's time. Every journey gives the same results.
- [x] Unit: none, shell only.
- [x] Live: run every journey in the documented order on a fresh `up.sh`, on the release branch head and then on the PR branch. Pass: every journey exits 0, and the status code on each line of `calls.log` matches between the two runs.
- [x] Perf: metric is the wall time of the full journey run, measured with `time` around the documented order on a fresh `up.sh`. Measure the release branch head first, 3 runs, and take the median. Fails if the branch's median is not at most half the baseline. Prototype result from 2026-12-08: one token mint took 3.3 s, 1.8 s and 1.0 s over 3 runs, and a 2026-12-04 run averaged 1.6 s per call over 111 calls. Token minting is the main cost.

## PR 5: embedded spec and fatal startup errors

Merged as [wickker/vault#38](https://github.com/wickker/vault/pull/38) on 2026-12-09. Verifier: PASS+NOTES at cc9bff9. The `env.Parse` exit can't trigger yet, because every `EnvConfig` field is a plain string.

- [x] Depends on: PR 4.
- [x] Files: `main.go`, `main_test.go`, `keys_contract_test.go`, `.claude/skills/verify/scripts/up.sh`, `SKILL.md`.
- [x] Change: `getSwagger` loads the spec with the generated `openapi.GetSwagger()` instead of reading `openapi/openapi.yaml` from disk. `loadEnv` exits when env parsing fails. A `ListenAndServe` error other than `ErrServerClosed` exits the process. `up.sh` stops copying the spec into the run folder.
- [x] Result: the binary runs from any folder. A taken port stops it with an error, not a silent hang.
- [x] Unit: `go test ./...` passes with the embedded spec.
- [x] Live: `up.sh` with no spec copy, then every journey. Pass: each exits 0. Then start a second `vault-server` while the first holds port 9000. Pass: it exits non-zero within 5 s and logs the bind error.
- [x] Perf: none, startup only.

## PR S1: end-of-phase sync

Merged as [wickker/vault#39](https://github.com/wickker/vault/pull/39) on 2026-12-09. Verifier: PASS+NOTES at ae2e853. It also found [wickker/vault#40](https://github.com/wickker/vault/issues/40): CORS splits `FRONTEND_ORIGINS` without trimming, so a space or trailing comma crashes startup.

- [x] Run `/maintain-verification-skill` and land its fixes as their own PR.

## PR 6: typed context keys and one caller helper

Merged as [wickker/vault#42](https://github.com/wickker/vault/pull/42) on 2026-12-09. Verifier: PASS+NOTES at 1816f3c. One behaviour change: `ContextWithFallback` makes a client disconnect cancel the request's database calls, so an unfinished write rolls back. `DeleteItem` runs in a transaction, and the verifier proved it stays all-or-nothing.

- [x] Depends on: S1.
- [x] Files: `middleware/auth.go`, `middleware/requestid.go`, `main.go` (`requestLogger`), `services/*.go`, `services/*_test.go`, `utils/` (delete), `CLAUDE.md` (the Layout and Rules sections name `utils/`, `getLogger` and `getUser`).
- [x] Change: one small package owns the context keys for user, logger and request ID, with typed keys and one accessor each. Middleware and services both use it. Each handler gets its user and user-scoped logger from one call. `services/commons.go` becomes `services/service.go`. The two `utils` helpers move to `services/` beside `items.go`. Test fakes move from `records_test.go` to `services/fakes_test.go`, with the `visit` type.
- [x] Result: no change a user can see. No string context keys remain.
- [x] Unit: `go test ./...` passes. `golangci-lint run` reports no SA1029.
- [x] Live: every journey exits 0, and every `server.log` line from a protected route still carries `user_id` and the request ID.
- [x] Perf: none, no hot path.
- [x] Docs check: the PR body says `Docs: none, refactor with no behaviour change` for the feature files.

## PR 7: business rules as Go tests against Postgres

Merged as [wickker/vault#43](https://github.com/wickker/vault/pull/43) on 2026-12-09. Verifier: PASS+NOTES at 17ffff7, then PASS at 2d794d9 after two fixes: the local-only guard checks every host pgx dials, and a deleted record on a live item is now covered. 15 `TestDB*` tests. Each of 22 deliberate breaks failed a test.

- [x] Depends on: PRs 1 and 6.
- [x] Files: `services/*_db_test.go` (new), `Makefile` (a `test-db` target), `.github/workflows/ci.yml` (a Postgres service container), `README.md`, `CLAUDE.md`.
- [x] Change: `TestMain` reads `TEST_DATABASE_URL`. If the variable is unset, the database tests skip. If it is set, `TestMain` applies `db/schemas/v*.sql` once, and each test gets a fresh database copied from that template. `make test-db` starts a `postgres:17` container and prints the URL. The tests call `VaultService` with the user put straight into the context. They cover what `cross-user.sh`, `client-encrypted.sh`, `keys.sh` and `verifier.sh` prove today: per-user scoping and 404s, version 2 bytes stored as sent, the version 1 409, key bundle create and replace, the verifier gate, soft deletes, and logs that never hold a sent value.
- [x] Result: `go test ./...` with a database proves the business rules in seconds, locally and in CI.
- [x] Unit: the new tests pass locally and in CI.
- [x] Live: two throwaway local edits, reverted before commit, prove the tests can fail. Remove the `clerk_user_id` filter from `GetItem`, and the cross-user test fails. Make the record insert store a changed value, and the stored-as-sent test fails. Record both failures in the PR body.
- [x] Perf: metric is the wall time of `go test ./...` against `make test-db`. Fails above 60 s.

## PR 8: shrink the journeys

Merged as [wickker/vault#44](https://github.com/wickker/vault/pull/44) on 2026-12-09. Verifier: PASS+NOTES at 1de4c0f, then PASS+NOTES at 3a304cb. The fix commit made `up.sh`'s Postgres wait stop failing on SIGPIPE (6 to 58 s down to about 5 s) and moved two key-bundle checks from the deleted journeys into Go tests. Journeys-only median 56.3 s on the base, 31.3 s on the head.

- [x] Depends on: PR 7.
- [x] Files: `.claude/skills/verify/scripts/journeys/` (delete `cross-user.sh`, `client-encrypted.sh`, `keys.sh` and `verifier.sh`; add `smoke.sh`), `SKILL.md`, `features/*.md`.
- [x] Change: `smoke.sh` drives one user through what the frontend does in a session, with real tokens: create a bundle, then create, read, update and delete a category, an item and a record. Each feature file points to the Go test that proves its rules, and to `smoke.sh` for the end-to-end path.
- [x] Result: the verify skill runs two journeys, `auth.sh` and `smoke.sh`.
- [x] Unit: `go test ./...` with a database passes.
- [x] Live: `up.sh`, `auth.sh`, `smoke.sh`. Pass: both exit 0, and `server.log` holds no value that `smoke.sh` sent.
- [x] Perf: metric is the wall time from `up.sh` to the end of `smoke.sh`. Compare it with PR 4's median. Fails if it is slower.

## PR 5c: CORS parses `FRONTEND_ORIGINS` like auth

Merged as [wickker/vault#46](https://github.com/wickker/vault/pull/46) on 2026-12-09. Verifier: PASS+NOTES at d987f6e. Three values that crashed startup now start, and allowed origins get byte-identical headers. [wickker/vault#40](https://github.com/wickker/vault/issues/40) closes when R-BE reaches `main`.

- [x] Depends on: PR 8.
- [x] Files: `middleware/cors.go`, `middleware/auth.go` if the shared parser moves, a test in `middleware/`.
- [x] Change: outside dev, CORS allows exactly the origins `parseOrigins` returns (trimmed, empty entries skipped), the same set auth checks `azp` against. Fixes [wickker/vault#40](https://github.com/wickker/vault/issues/40).
- [x] Result: `https://a.example, https://b.example` and `https://a.example,` start the server, and both origins get CORS headers. Today each panics at startup.
- [x] Unit: a test builds the CORS middleware from those two values without a panic, and a preflight from each listed origin gets `Access-Control-Allow-Origin` while an unlisted origin does not.
- [x] Live: start the binary with `ENV` not dev and `FRONTEND_ORIGINS` set to each value above. Pass: it starts, and a preflight `OPTIONS` from a listed origin gets the header. Then `auth.sh` and `smoke.sh` on a fresh `up.sh`. Pass: both exit 0.
- [x] Perf: none.

## PR 5b: auth without a Clerk call per request

Merged as [wickker/vault#47](https://github.com/wickker/vault/pull/47) on 2026-12-09. Median server time per protected call went from 476.8 ms to 1.4 ms, and journeys-only time from 34.4 s to 12.6 s. One run made 1 key fetch and 0 user lookups, against 41 and 38 on the base. Four review rounds: the first PASS+NOTES at 8e03d95 (38 attack cases, all refused) asked for an hourly key refresh; a FAIL at 43b369c found cached-kid requests queued behind a hanging refresh; PASS+NOTES at c3cf575 found unknown kids could build an unbounded queue while Clerk hung; PASS+NOTES at ec8bdeb.

- [x] Depends on: PR 5c.
- [x] Files: `middleware/auth.go`, `reqctx/reqctx.go`, `services/service.go`, the Go tests that put a user in the context, `CLAUDE.md`, `SKILL.md`, `features/auth.md`.
- [x] Change: auth verifies the JWT against a cached Clerk JWK, looked up by `kid`. An unknown `kid` fetches the key set again, at most once every few seconds, so a key rotation still works. Auth drops `user.Get` and stores only `claims.Subject`. `reqctx` holds a user ID string, and `caller` returns it.
- [x] Result: a protected call makes no request to Clerk once the key is cached. The `azp` check, expiry check and 401 bodies stay as they are.
- [x] Unit: tests cover a cached key, an unknown `kid` that triggers one refetch, a refetch that fails (401, not a panic), and no more than one refetch inside the limit window.
- [x] Live: `auth.sh` and `smoke.sh` on a fresh `up.sh`. Pass: both exit 0, with the same statuses as before. Count requests from the server to Clerk during the run. Pass: one key fetch at most, and no user lookups.
- [x] Perf: metric is the median server time per protected call in `server.log`, and the journeys-only wall time, 3 runs each on base and head. Fails if either is slower.

## PR S2: end-of-phase sync

Merged as [wickker/vault#49](https://github.com/wickker/vault/pull/49) on 2026-12-09. Verifier: PASS+NOTES at b6b9909. No product gaps. It corrected feature-file claims that overstated their proof and added `smoke.sh` checks that category and item updates persist and that the bundle 400s return the right body.

- [x] Run `/maintain-verification-skill` and land its fixes as their own PR.

## Decisions

- **Keep item search, filter and sort on the server.** The owner decided on 2026-12-08, even though the frontend filters and sorts in the browser.
- **Remove version 1 migration, keep the version 1 write block.** On 2026-12-08 a read-only count on Neon `main` found 3 categories, 60 items and 80 records, all version 2 and all live. The 409 stays because a tab still running an old frontend would send unencrypted names and values.
- **Go tests for the rules, Clerk only for auth.** The rules don't depend on how the token was minted. `auth.sh` keeps the `azp` checks on real tokens, and `smoke.sh` keeps one real end-to-end path.
- **No Neon branch for tests.** Every test database is a local or CI container. `CLAUDE.md` already forbids pointing verification at Neon.
- **`TestMain` and `make test-db`, not `testcontainers-go`.** No new dependency, and the Docker step stays visible.
- **No `cmd/` and `internal/` layout.** Vault is one binary that nothing imports, so the move would touch every import for no gain.
- **Auth trusts the verified token for the user ID.** Added 2026-12-09 as PR 5b. The per-request `user.Get` only checked the user still exists in Clerk, and services use only the ID. Without it, a user deleted in Clerk keeps access until their token expires, at most 60 s. A revoked session already worked that way, because nothing checks sessions.
- **No parallel journeys.** After PR 8 only two journeys remain, so a configurable port and a database per journey would buy little.

## What stays unproven

- The Go tests put the user straight into the context, so they don't cover token parsing or the `azp` check. `auth.sh` is the only proof of those.
- The 50 s token reuse assumes Clerk's 60 s expiry and little clock skew. A token that expires early shows up as a 401 in a journey, not as silent data.
- An owner moving an item to another of their categories is checked only by a manual recipe in `features/items.md`.
- No test sends an item search phrase from the middle of a name or in another case, or checks the order `order_by` returns.
- `TestDBVerifierGatesPasswordReplacement`'s "another bundle's" case sends random bytes, the same as its "wrong verifier" case.
- How long an old frontend tab can stay open before the PWA update check replaces it. The 409 covers that window, but its length is unmeasured.
