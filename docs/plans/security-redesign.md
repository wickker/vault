# Vault security redesign plan

Status: draft for review. Nothing here is built yet. PR 0 ([wickker/vault#8](https://github.com/wickker/vault/pull/8)) is merged and gives every PR below its live check.

## What changes

Today the server encrypts every record value with one key from `ENCRYPTION_KEY`. Anyone who holds the database and that key can read every user's secrets. After this plan:

- The browser encrypts record values and the names of records, items, and categories before they leave the device. The server stores only ciphertext.
- Each user has a random vault key. The server stores two wrapped copies of it. A key from the user's master password (Argon2id) wraps one copy. A recovery key that the user saves at setup wraps the other copy.
- A forgotten master password is recoverable with the recovery key. Losing both is not recoverable. That is the cost of a server that cannot read secrets.
- The backend first gets a hardening pass. It fixes the `azp` hole, logs that can leak plaintext, ownership errors that return 500, and a legacy decrypt that can panic.
- `ENCRYPTION_KEY` is deleted after every user has migrated.

## Decisions already made

- No database backups, no server escrow of keys, and no scheduled rotation of keys or the Neon password. The owner reset the Neon password in November 2026.
- Vault serves many users, because Clerk sign-up is open to anyone.
- The PWA `registerType: 'autoUpdate'` change waits for the frontend pruning pass. It is out of this plan.

## Decisions

- **Verifier gate: yes, on key replacement only.** The owner agreed on 2026-12-02. `PUT /keys/password` requires a value that the browser derives from the master password or the recovery key. It stops a stolen Clerk session from overwriting the wrapped keys and locking the owner out. It does not stop a hostile server. Bitwarden and Proton check a password proof on the server for key and account changes. No major vendor re-prompts for a single item delete by default, and Vault's deletes are already soft. Export runs in the browser, so a server check can't gate it. PR 17 holds it.

## Landing order and dependencies

Each repo works in its own session. Backend PRs run in `vault`. Frontend PRs run in `vaultfrontend`.

| PR | Repo | Title | Waits for | Review gate |
| --- | --- | --- | --- | --- |
| 1 | vault | `fix(auth): match azp exactly and reject an empty azp` | none | |
| 2 | vault | `refactor(logging): log fields, never request bodies` | 1 | |
| 3 | vault | `fix(services): check ownership in SQL and return 404` | 2 | |
| 4 | vault | `refactor(services): one error response helper with generic messages` | 3 | |
| 5 | vault | `fix(utils): validate length and padding in legacy Decrypt` | none | |
| 6 | vault | `docs(verify): end-of-phase sync of the verify skill` | 1 to 5 | |
| 7 | vault | `feat(keys): store wrapped vault keys` | 6 | |
| 8 | vault | `feat(api): accept client-encrypted names and values` | 7 | |
| 9 | vaultfrontend | `feat(crypto): add the vault key module` | none | |
| 10 | vaultfrontend | `feat(keys): master password setup and recovery key` | 7, 9 | yes |
| 11 | vaultfrontend | `feat(keys): unlock screen and in-memory key` | 10 | yes |
| 12 | vaultfrontend | `feat(records): encrypt and decrypt in the browser` | 8, 11 | yes |
| 13 | vault | `feat(migration): block v1 writes after a user has keys` | 8 | |
| 14 | vaultfrontend | `feat(migration): re-encrypt v1 data after unlock` | 12, 13 | yes |
| 15 | vaultfrontend | `feat(keys): recover with the recovery key` | 11 | yes |
| 16 | both | `docs(verify): end-of-phase sync of both verify skills` | 14, 15 | |
| 17 | both | Verifier gate on `PUT /keys/password` | 15 | yes |
| 18 | vault | `chore(crypto): delete server-side encryption and ENCRYPTION_KEY` | 14, and zero v1 rows for 30 days | |

PRs 1 and 5 touch different files and can run in parallel with each other. PRs 2, 3, and 4 all edit `services/*.go`, so they land one at a time. PR 9 touches only the frontend and can start at any time.

The vault verify instance uses fixed port 9000 and the container name `vault-verify-pg`. Only one live check can run at a time, across both repos and all worktrees. Before a live check, list the other Claude sessions and tell them you are using port 9000.

## Owner tasks outside the PRs

- [ ] Turn on 2FA for the Railway, Neon, Clerk dashboard, and GitHub accounts.
- [ ] In the Clerk dashboard, allow users to add MFA, and turn it on for your own account.
- [x] Neon role `vault_app` with only `SELECT`, `INSERT`, and `UPDATE` on the app tables, plus `USAGE` on their sequences. Default privileges give it the same on new tables owned by `neondb_owner`. Railway's `DATABASE_URL` uses it. Done 2026-12-02. Two rules follow from it: apply migrations as `neondb_owner`, and keep every delete soft, because the app role has no `DELETE`.

## Phase 1: backend hardening

### PR 1: `fix(auth): match azp exactly and reject an empty azp`

- [ ] Depends on: nothing.
- [ ] Files: `middleware/auth.go`, `middleware/auth_test.go` (new), `main.go`, `.claude/skills/verify/features/auth.md`, `.claude/skills/verify/SKILL.md`.
- [ ] Change: split `FRONTEND_ORIGINS` on commas into a set, and trim spaces. Reject an empty `azp`. Accept only an exact match. Attach `Auth` to the `protected` route group in `main.go`, and delete the `strings.Contains(path, "protected")` check.
- [ ] Result: a token with no `azp`, or with `azp=http://localhost`, gets 401.
- [ ] Unit: `go test ./middleware/` covers the allowlist function with an exact match, an empty value, a prefix, a different case, spaces around the commas, and two origins.
- [ ] Live: in a worktree, run `up.sh`, then `journeys/auth.sh`. Pass when the script exits with 0 and every line starts with `ok`. Also check that `curl -s localhost:9000/` still returns `"Vault is up!"` without a token.
- [ ] Perf: n/a. The check runs once per request on a set of one or two strings.
- [ ] Docs: update the "Known baseline" in `SKILL.md`, because `auth.sh` now passes.

### PR 2: `refactor(logging): log fields, never request bodies`

- [ ] Depends on: PR 1.
- [ ] Files: `services/*.go`, `main.go` (`errorHandler`), `middleware/requestid.go`, `services/records_test.go` (new), `.claude/skills/verify/features/records.md`.
- [ ] Change: replace `Msgf` lines that print `%+v` structs with zerolog fields such as `user_id`, `item_id`, and `record_id`. Never log `value`, ciphertext, or a whole request. Accept a client `X-Request-Id` only if it is a UUID, and otherwise generate one, so a client cannot write arbitrary text into the logs.
- [ ] Result: no log line can contain a record value.
- [ ] Unit: build a `VaultService` with a 5-byte key so that `utils.Encrypt` fails. Call `CreateRecord` and `UpdateRecord` with the value `leak-check`. Capture the zerolog output. Pass when the output contains the `user_id` field and does not contain `leak-check`.
- [ ] Live: in a worktree, drive the Records feature file. Pass when `grep -c -e hunter2-verify -e new-verify server.log` prints 0, and when `server.log` lines carry `user_id`.
- [ ] Perf: n/a.

### PR 3: `fix(services): check ownership in SQL and return 404`

- [ ] Depends on: PR 2.
- [ ] Files: `db/queries/*.sql`, `db/sqlc/*` (regenerated with `sqlc generate`), `services/*.go`, `.claude/skills/verify/scripts/journeys/cross-user.sh`, `.claude/skills/verify/features/cross-user-isolation.md`, `.claude/skills/verify/SKILL.md`.
- [ ] Change: add `clerk_user_id` to the `WHERE` clause of every read, update, and delete, including record queries through a join on `items`. Delete `GetRecordUserID` and the compare-in-Go checks. Map `pgx.ErrNoRows` to 404 with the message `not found`.
- [ ] Result: user B gets 404 on every ID that belongs to user A. The response does not show whether the ID exists.
- [ ] Unit: `go build ./...`. A table test checks that the mapping turns `pgx.ErrNoRows` into a 404.
- [ ] Live: change `expect_reject` in `cross-user.sh` to require 404, then run it in a worktree. Pass when it exits with 0. Then drive the create, update, and delete steps in the Categories, Items, and Records feature files as user A. Pass when each step gets its documented status.
- [ ] Perf: n/a. Each request runs the same number of queries or one fewer.

### PR 4: `refactor(services): one error response helper with generic messages`

- [ ] Depends on: PR 3.
- [ ] Files: `services/responses.go` (new), `services/*.go`, `main.go`, `middleware/auth.go`.
- [ ] Change: one helper builds each 4XX and 5XX response. A 5XX body says `internal error` and includes the request ID. A 401 says `unauthorized`. Validation errors (400) keep the OpenAPI validator's message, because it names the bad field and holds no internals.
- [ ] Result: no response body contains `no rows in result set`, a SQL error, or a Clerk error.
- [ ] Unit: `go build ./...`. A test checks that the helper hides the wrapped error.
- [ ] Live: run `cross-user.sh` and `auth.sh` in a worktree. Pass when both exit with 0 and `calls.log` contains neither `no rows` nor `does not belong`.
- [ ] Perf: n/a.

### PR 5: `fix(utils): validate length and padding in legacy Decrypt`

- [ ] Depends on: nothing.
- [ ] Files: `utils/encryptionutils.go`, `utils/encryptionutils_test.go` (new).
- [ ] Change: return an error, not a panic, when the input is not hex, is shorter than two blocks, is not a multiple of the block size, or has invalid PKCS#7 padding.
- [ ] Result: a corrupt row gives a 500 for that one request instead of a crash.
- [ ] Unit: a table test covers each bad input and a round trip. Run `go test -fuzz=FuzzDecrypt -fuzztime=30s ./utils/`, and pass when no input panics.
- [ ] Live: in a worktree, drive the Records feature file. Pass when every step gets its documented status.
- [ ] Perf: n/a.

### PR 6: `docs(verify): end-of-phase sync of the verify skill`

- [ ] Depends on: PRs 1 to 5.
- [ ] Change: run `/maintain-verification-skill` in `vault` and land its fixes as their own PR.
- [ ] Live: the skill drives every feature file once. Pass when every feature file's steps succeed at the PR's head.

## Phase 2: encryption in the browser

### PR 7: `feat(keys): store wrapped vault keys`

- [ ] Depends on: PR 6.
- [ ] Files: `db/schemas/v3.sql` (new), `db/queries/keys.sql` (new), `db/sqlc/*`, `openapi/openapi.yaml`, `openapi/*.gen.go` (regenerated with `make server` and `make models`), `services/keys.go` (new), `.claude/skills/verify/features/keys.md` (new), `.claude/skills/verify/features/README.md`.
- [ ] Change: a `user_keys` table with `clerk_user_id` as its primary key, `wrapped_key_password`, `wrapped_key_recovery`, `kdf_salt`, `kdf_params` (JSON), and timestamps. `GET /keys` returns the caller's bundle or 404. `POST /keys` creates it once, and returns 409 if a bundle exists. `PUT /keys/password` replaces only `wrapped_key_password` and `kdf_params`. The server never sees a key in plaintext.
- [ ] Result: the frontend can store and fetch a key bundle.
- [ ] Unit: `go build ./...`.
- [ ] Live: as user A, `POST /keys` returns 201, and a second `POST` returns 409. User B gets 404 on `GET /keys` for A's data, and B's own `GET /keys` returns 404 until B creates a bundle. The database row holds the exact bytes that the client sent.
- [ ] Perf: n/a.
- [ ] Architect first: run `/architect` on the bundle format, including the `kdf_params` fields, the version byte, and the base64 encoding. PR 9 must use the same format.

### PR 8: `feat(api): accept client-encrypted names and values`

- [ ] Depends on: PR 7.
- [ ] Files: `db/schemas/v4.sql` (new), `db/queries/*.sql`, `db/sqlc/*`, `openapi/openapi.yaml`, `openapi/*.gen.go`, `services/*.go`, feature files for categories, items, and records.
- [ ] Change: add `enc_version` (1 or 2) to `categories`, `items`, and `records`, and widen `name` to `TEXT` so that ciphertext fits. For version 2 rows, the server stores and returns `name` and `value` exactly as sent and never calls `utils.Encrypt` or `utils.Decrypt`. Version 1 rows behave as today. For version 2 rows, `search_phrase` and `order_by=name_*` move to the client.
- [ ] Result: the API serves both versions side by side.
- [ ] Unit: `go build ./...`.
- [ ] Live: create a version 2 record with an opaque value through `api.sh`. Pass when the database value equals the sent string byte for byte and a read returns it unchanged. Then run the version 1 Records feature file, and pass when every step gets its documented status.
- [ ] Perf: n/a.

### PR 9: `feat(crypto): add the vault key module`

- [ ] Depends on: nothing. PR 7's bundle format must match before PR 10.
- [ ] Files: `src/crypto/*` (new), `package.json` (adds Vitest and an Argon2id WASM library), `vite.config.ts`.
- [ ] Change: functions that generate a vault key, derive a key from the master password with Argon2id (at least 19 MiB, 2 passes, 1 lane, as the starting point from OWASP), wrap and unwrap with AES-GCM through WebCrypto, encrypt and decrypt a field with additional data that binds the user, table, row ID, field, and version, and create and parse a recovery key of 128 random bits.
- [ ] Result: no UI change.
- [ ] Unit: `yarn vitest run` covers round trips, a wrong password that fails to unwrap, swapped additional data that fails to decrypt, and the Argon2id test vector from RFC 9106.
- [ ] Live: n/a. No screen uses the module yet.
- [ ] Perf: metric is the time to derive and unwrap at the chosen parameters. Probe it in Chrome with CPU throttling at 4x through the frontend verify skill's browser session. Measure that baseline first. Fail above 3 seconds, and if it fails, lower the memory cost and record the new parameters.

### PR 10: `feat(keys): master password setup and recovery key`

- [ ] Depends on: PRs 7 and 9.
- [ ] Files: `src/components/Keys/Setup/*` (new), `src/services/index.ts`, `src/@types/keys.ts` (new), `src/hooks/queries/useKeys.ts` (new), `src/App.tsx`, `package.json` (adds `@zxcvbn-ts/core`), the frontend feature map.
- [ ] Change: a signed-in user with no key bundle sees a setup screen. The user picks a master password that the strength meter accepts. The app shows the recovery key, and the user must type it back before setup finishes. The app then calls `POST /keys`.
- [ ] Result: a new user cannot reach the dashboard until a key bundle exists.
- [ ] Unit: `yarn build` and `yarn vitest run`.
- [ ] Live: with the frontend verify skill, sign in as a new test user. Pass when the dashboard is unreachable before setup, a weak password is refused, a wrong recovery key retype is refused, the row in `user_keys` exists after setup, and no network request body contains the master password or the recovery key.
- [ ] Perf: n/a beyond PR 9.
- [ ] Review gate: the owner reviews the setup screens before merge.

### PR 11: `feat(keys): unlock screen and in-memory key`

- [ ] Depends on: PR 10.
- [ ] Files: `src/components/Keys/Unlock/*` (new), `src/contexts/useVaultKeyContext/*` (new), `src/components/commons/AuthRequired/index.tsx`, the frontend feature map.
- [ ] Change: after Clerk sign-in, the app asks for the master password and keeps the unwrapped vault key in React state only. The vault locks on reload, on sign-out, and after 15 minutes without input in the app. Bitwarden's web vault uses the same default and also locks on reload.
- [ ] Result: the vault key never reaches `localStorage`, `sessionStorage`, IndexedDB, or a cookie.
- [ ] Live: with the frontend verify skill, unlock as user A. Pass when a wrong password shows an error, the right one opens the dashboard, a reload shows the unlock screen, and a browser eval of all four storage areas finds no key material.
- [ ] Review gate: yes.

### PR 12: `feat(records): encrypt and decrypt in the browser`

- [ ] Depends on: PRs 8 and 11.
- [ ] Files: `src/services/index.ts`, `src/hooks/queries/*`, `src/@types/*`, `src/components/Main/Dashboard/*`, `src/components/Item/*`, `src/components/Categories/*`, the frontend feature map.
- [ ] Change: every new or edited category, item, and record is sent as `enc_version` 2 with encrypted `name` and `value`. Reads decrypt version 2 rows. Search, the category filter, and sort run in the browser.
- [ ] Result: the server receives and stores no plaintext for new data.
- [ ] Live: with the frontend verify skill, create a category, an item, and a record as user A. Pass when the request bodies in the network log contain no plaintext, the database rows hold ciphertext with `enc_version = 2`, the UI shows the plaintext, and search finds the item.
- [ ] Perf: metric is the time from opening the dashboard to the first render with 200 items, under 4x CPU throttling. Measure the PR 11 baseline first. Fail above twice the baseline or above 1 second.
- [ ] Review gate: yes.

### PR 13: `feat(migration): block v1 writes after a user has keys`

- [ ] Depends on: PR 8.
- [ ] Files: `services/*.go`, `db/queries/*.sql`, `openapi/openapi.yaml`, `openapi/*.gen.go`, the backend feature map.
- [ ] Change: once a user has a key bundle, the API rejects version 1 writes from that user with 409. `GET /migration/status` returns the caller's count of version 1 rows. Version 1 reads keep working so that the browser can re-encrypt them.
- [ ] Live: as a user with a bundle, a version 1 `POST /records` returns 409 and a version 2 one returns 201. `GET /migration/status` counts drop as rows move.

### PR 14: `feat(migration): re-encrypt v1 data after unlock`

- [ ] Depends on: PRs 12 and 13.
- [ ] Files: `src/components/Keys/Migration/*` (new), `src/hooks/queries/useMigration.ts` (new), the frontend feature map.
- [ ] Change: after unlock, if `GET /migration/status` reports version 1 rows, the app reads each row, encrypts it, writes it as version 2, and reads it back to compare. It works one row at a time, so it can resume after a crash. Any row that fails the comparison is skipped and listed.
- [ ] Live: seed version 1 data for a test user through `api.sh` before setup. Then run setup and unlock in the browser. Pass when every row ends with `enc_version = 2` and the UI shows the same names and values. Close the tab partway through, then unlock again, and pass when the migration finishes without duplicates.
- [ ] Review gate: yes.

### PR 15: `feat(keys): recover with the recovery key`

- [ ] Depends on: PR 11.
- [ ] Files: `src/components/Keys/Recover/*` (new), `src/services/index.ts`, the frontend feature map.
- [ ] Change: "Forgot master password" asks for the recovery key, unwraps the vault key, asks for a new master password, and calls `PUT /keys/password`. Records are not re-encrypted.
- [ ] Live: recover as a test user. Pass when the new password unlocks, the old password fails, and every record still decrypts.
- [ ] Review gate: yes.

### PR 16: `docs(verify): end-of-phase sync of both verify skills`

- [ ] Depends on: PRs 14 and 15.
- [ ] Change: run `/maintain-verification-skill` in each repo and land each one's fixes as its own PR.

### PR 17: `feat(keys): verifier gate on key replacement`

- [ ] Depends on: PR 15.
- [ ] Change: at setup the browser derives two verifiers with HKDF, one from the password key and one from the recovery key, and sends both. The server stores a hash of each. `PUT /keys/password` requires either verifier: the password one for a password change, the recovery one for recovery. Failed checks are rate-limited per user. Item and category deletes stay ungated soft deletes.
- [ ] Live: a session that has a valid Clerk token but a wrong verifier gets 403 on `PUT /keys/password`, and the stored bundle is unchanged.

## Phase 3: remove server-side encryption

### PR 18: `chore(crypto): delete server-side encryption and ENCRYPTION_KEY`

- [ ] Depends on: PR 14, and `GET /migration/status` reports zero version 1 rows for every user for 30 days. The 30 days cover Neon's longest history window, which keeps old CBC ciphertext.
- [ ] Change: delete `utils.Encrypt`, `utils.Decrypt`, the version 1 code paths, and `EncryptionKey` from `config/config.go`. Then the owner deletes `ENCRYPTION_KEY` from Railway.
- [ ] Live: the full backend and frontend feature maps pass with `ENCRYPTION_KEY` unset.

## What stays unproven

- The Argon2id parameters on real low-end phones. PR 9 measures a throttled desktop Chrome only.
- Dormant users who never sign in after PR 14 keep version 1 rows, and they block PR 18. The plan has no answer for them yet. Options are to email them, or to set a deadline and delete their data.
- A hostile host that serves modified frontend JavaScript can still read secrets at unlock. This plan does not cover that threat.
