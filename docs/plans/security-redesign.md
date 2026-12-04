# Vault security redesign plan

Status: in progress. PR 0 ([wickker/vault#8](https://github.com/wickker/vault/pull/8)) is merged and gives every PR below its live check. PRs 1 to 8 are merged into `release/security-redesign` (2026-12-03): PR 1 as [#9](https://github.com/wickker/vault/pull/9), PRs 2 to 5 as [#17](https://github.com/wickker/vault/pull/17) (reviewed as #11, #12, #13 and #10), PR 6 as [#18](https://github.com/wickker/vault/pull/18), PR 7 as [#14](https://github.com/wickker/vault/pull/14), and PR 8 as [#15](https://github.com/wickker/vault/pull/15). Frontend: PR 9 is verified and open as [wickker/vaultfrontend#20](https://github.com/wickker/vaultfrontend/pull/20) against `release/security-redesign` in vaultfrontend. PR 10 is verified and open as [wickker/vaultfrontend#21](https://github.com/wickker/vaultfrontend/pull/21), stacked on it. PR 11 is verified and open as [wickker/vaultfrontend#22](https://github.com/wickker/vaultfrontend/pull/22), stacked on PR 10. PR 12 is verified and open as [wickker/vaultfrontend#23](https://github.com/wickker/vaultfrontend/pull/23), stacked on PR 11. Nothing merges until the owner reviews. PR 13 is verified and open as [wickker/vault#20](https://github.com/wickker/vault/pull/20) against `release/security-redesign`. PR 14 is verified and open as [wickker/vault#21](https://github.com/wickker/vault/pull/21) (stacked on PR 13) and [wickker/vaultfrontend#24](https://github.com/wickker/vaultfrontend/pull/24) (stacked on PR 12). PR 15 is verified and open as [wickker/vaultfrontend#25](https://github.com/wickker/vaultfrontend/pull/25), stacked on PR 14. PR 16 is verified and open as [wickker/vaultfrontend#26](https://github.com/wickker/vaultfrontend/pull/26), stacked on PR 15. PR 17 is verified and open as [wickker/vaultfrontend#27](https://github.com/wickker/vaultfrontend/pull/27), stacked on PR 16 to avoid an `App.tsx` conflict. PR 18 is verified and open as [wickker/vault#22](https://github.com/wickker/vault/pull/22) (stacked on PR 14) and [wickker/vaultfrontend#28](https://github.com/wickker/vaultfrontend/pull/28) (stacked on PR 17). On 2026-12-04 every PR above was merged into `release/security-redesign` with merge commits: vault #20, #21 and #22 (release at 5c0ce1d), and vaultfrontend #20 to #28 (release at 5bf7cdb). Each release tree equals the verified PR 18 head. Released to production on 2026-12-04: Neon restore branch `pre-security-redesign-2026-12-04` (expires 2026-12-11), then `v3.sql`, `v4.sql` and `v5.sql` on Neon `main` as `neondb_owner` (v5: INSERT 4, UPDATE 47), then [wickker/vault#23](https://github.com/wickker/vault/pull/23) to `main` (Railway deploy at 5ba61bc) and [wickker/vaultfrontend#29](https://github.com/wickker/vaultfrontend/pull/29) to `main` (Sevalla, 4a24f3a). Production had 150 live version 1 rows across 5 Clerk users, not one. PRs 13 to 20 were renumbered on 2026-12-03 into landing order, and the Default category fix became PR 14. Open bug from the PR 6 live pass: [#19](https://github.com/wickker/vault/issues/19). This plan is committed in `docs/plans/`. Its explainer is `security-redesign-explainer.html` and its screens are `security-redesign-hifis.html`, both in Brain at `Wiki/Personal/Projects/Vault/` (see "Plans and design files" in `CLAUDE.md`).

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

- **Salt: one per master password, stored on the server.** Argon2id's salt is 16 random bytes in `user_keys.kdf_salt`, returned by `GET /keys`. It is not a secret. A password change or a recovery sends a new random salt with the new password copy. Record fields use a fresh AES-GCM nonce per encryption, never the salt. The recovery key is 128 random bits, so it goes through HKDF with no salt and no Argon2id.
- **Screen spec: `security-redesign-hifis.html`.** Until 2026-12-04 this was the explainer page's "New screens" section, which was not to scale; the PRs below that cite it were built to that section. The hifis file fixes each screen's route, copy, accessible names, test ids and layout. PRs 10, 11, 15 and 16 build to it, and the frontend verify skill's feature files drive the screens by those handles. A change to a handle updates the page and the feature file in the same PR.
- **Verifier gate: yes, on key replacement only.** The owner agreed on 2026-12-02. `PUT /keys/password` requires a value that the browser derives from the master password or the recovery key. It stops a stolen Clerk session from overwriting the wrapped keys and locking the owner out. It does not stop a hostile server. Bitwarden and Proton check a password proof on the server for key and account changes. No major vendor re-prompts for a single item delete by default, and Vault's deletes are already soft. Export runs in the browser, so a server check can't gate it. PR 19 holds it.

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
| 14 | both | `fix(categories): give each user a real Default category` | 12 | |
| 15 | vaultfrontend | `feat(migration): re-encrypt v1 data after unlock` | 12, 13, 14 | yes |
| 16 | vaultfrontend | `feat(keys): recover with the recovery key` | 11 | yes |
| 17 | vaultfrontend | `fix(pwa): check for app updates while the app stays open` | none | |
| 18 | both | `docs(verify): end-of-phase sync of both verify skills` | 13 to 17 | |
| 19 | both | Verifier gate on `PUT /keys/password` | 16 | yes |
| 20 | vault | `chore(crypto): delete server-side encryption and ENCRYPTION_KEY` | 15, and zero v1 rows for 30 days | |
| 21 | vault | `fix(server): run Gin in release mode outside dev` | none, targets `main` | |

PRs 1 and 5 touch different files and can run in parallel with each other. PRs 2, 3, and 4 all edit `services/*.go`, so they land one at a time. PR 9 touches only the frontend and can start at any time.

The vault verify instance uses fixed port 9000 and the container name `vault-verify-pg`. Only one live check can run at a time, across both repos and all worktrees. Before a live check, list the other Claude sessions and tell them you are using port 9000.

## Owner tasks outside the PRs

- [ ] Turn on 2FA for the Railway, Neon, Clerk dashboard, and GitHub accounts.
- [ ] In the Clerk dashboard, allow users to add MFA, and turn it on for your own account.
- [ ] Set `GIN_MODE=release` in Railway's variables for the `vault` service, so production stops running Gin in debug mode before PR 21 lands. Found 2026-12-04 during the release: the Railway logs print Gin's debug route table and warnings.
- [x] Neon role `vault_app` with only `SELECT`, `INSERT`, and `UPDATE` on the app tables, plus `USAGE` on their sequences. Default privileges give it the same on new tables owned by `neondb_owner`. Railway's `DATABASE_URL` uses it. Done 2026-12-02. Two rules follow from it: apply migrations as `neondb_owner`, and keep every delete soft, because the app role has no `DELETE`.

## Phase 1: backend hardening

### PR 1: `fix(auth): match azp exactly and reject an empty azp`

- [x] Depends on: nothing.
- [x] Files: `middleware/auth.go`, `middleware/auth_test.go` (new), `main.go`, `.claude/skills/verify/features/auth.md`, `.claude/skills/verify/SKILL.md`, `CLAUDE.md`.
- [x] Change: split `FRONTEND_ORIGINS` on commas into a set, and trim spaces. Reject an empty `azp`. Accept only an exact match. Attach `Auth` to the `protected` route group in `main.go`, and delete the `strings.Contains(path, "protected")` check.
- [x] Result: a token with no `azp`, or with `azp=http://localhost`, gets 401.
- [x] Unit: `go test ./middleware/` covers the allowlist function with an exact match, an empty value, a prefix, a different case, spaces around the commas, and two origins.
- [x] Live: in a worktree, run `up.sh`, then `journeys/auth.sh`. Pass when the script exits with 0 and every line starts with `ok`. Also check that `curl -s localhost:9000/` still returns `"Vault is up!"` without a token.
- [x] Perf: n/a. The check runs once per request on a set of one or two strings.
- [x] Docs: update the "Known baseline" in `SKILL.md`, because `auth.sh` now passes.
- Evidence: [#9](https://github.com/wickker/vault/pull/9), body and verifier comments. Reconciled 2026-12-03.

### PR 2: `refactor(logging): log fields, never request bodies`

- [x] Depends on: PR 1.
- [x] Files: `services/*.go`, `main.go` (`errorHandler`), `middleware/requestid.go`, `middleware/requestid_test.go` (new), `services/records_test.go` (new), `.claude/skills/verify/features/records.md`, `CLAUDE.md`.
- [x] Change: replace `Msgf` lines that print `%+v` structs with zerolog fields such as `user_id`, `item_id`, and `record_id`. Never log `value`, ciphertext, or a whole request. Accept a client `X-Request-Id` only if it is a UUID, and otherwise generate one, so a client cannot write arbitrary text into the logs.
- [x] Result: no log line can contain a record value.
- [x] Unit: `TestRecordWritesLogUserIDAndNeverTheValue` (create and update, encrypt fails, DB fails) captures the zerolog output and passes when it has `user_id` and not `leak-check`. `TestRequestIDAcceptsOnlyCanonicalUUIDs` covers the request ID.
- [x] Live: in a worktree, drive the Records feature file. Pass when `grep -c -e hunter2-verify -e new-verify server.log` prints 0, and when `server.log` lines carry `user_id`.
- [x] Perf: n/a.
- Evidence: [#11](https://github.com/wickker/vault/pull/11), body and verifier comments. Landed through [#17](https://github.com/wickker/vault/pull/17). Reconciled 2026-12-03.

### PR 3: `fix(services): check ownership in SQL and return 404`

- [x] Depends on: PR 2.
- [x] Files: `db/queries/*.sql`, `db/sqlc/*` (regenerated with `sqlc generate`), `services/*.go`, `services/not_found_test.go` (new), `services/records_test.go`, `.claude/skills/verify/scripts/journeys/cross-user.sh`, `.claude/skills/verify/features/{cross-user-isolation,categories,items,records}.md`, `.claude/skills/verify/SKILL.md`.
- [x] Change: add `clerk_user_id` to the `WHERE` clause of every read, update, and delete, including record queries through a join on `items`. Delete `GetRecordUserID` and the compare-in-Go checks. Map `pgx.ErrNoRows` to 404 with the message `not found` (`isNotFound`). Creating or updating an item also requires the caller's own, not-deleted `category_id`. Updates and deletes skip soft-deleted rows, so a repeat delete gets 404 and `deleted_at` is not re-stamped.
- [x] Result: user B gets 404 on every ID that belongs to user A. The response does not show whether the ID exists.
- [x] Unit: `go build ./...`. A table test checks that the mapping turns `pgx.ErrNoRows` into a 404.
- [x] Live: change `expect_reject` in `cross-user.sh` to require 404, then run it in a worktree. Pass when it exits with 0. Then drive the create, update, and delete steps in the Categories, Items, and Records feature files as user A. Pass when each step gets its documented status.
- [x] Perf: n/a. Each request runs the same number of queries or one fewer.
- Evidence: [#12](https://github.com/wickker/vault/pull/12), body and verifier comments. Landed through [#17](https://github.com/wickker/vault/pull/17). Reconciled 2026-12-03.

### PR 4: `refactor(services): one error response helper with generic messages`

- [x] Depends on: PR 3.
- [x] Files: `services/responses.go` (new), `services/responses_test.go` (new), `services/*.go`, `main.go`, `main_test.go` (new), `middleware/auth.go`, `middleware/auth_test.go`, `.claude/skills/verify/features/{auth,categories,items,records}.md`.
- [x] Change: helpers in `services/responses.go` (`clientError`, `unauthorized`, `notFound`, `conflict`, `serverError(ctx)`) build every handler 4XX and 5XX. A handler 5XX says `internal error (request ID <id>)` and takes no error. `errorHandler` in `main.go` says `internal error` with no ID. Every 401 says `unauthorized`. Validation errors (400) keep the OpenAPI validator's message. Deleting a category that still has items returns 409, not 500.
- [x] Result: no response body contains `no rows in result set`, a SQL error, or a Clerk error.
- [x] Unit: `go build ./...`. A test checks that the helper hides the wrapped error.
- [x] Live: run `cross-user.sh` and `auth.sh` in a worktree. Pass when both exit with 0 and `calls.log` contains neither `no rows` nor `does not belong`.
- [x] Perf: n/a.
- Evidence: [#13](https://github.com/wickker/vault/pull/13), body and verifier comments. Landed through [#17](https://github.com/wickker/vault/pull/17). Reconciled 2026-12-03.

### PR 5: `fix(utils): validate length and padding in legacy Decrypt`

- [x] Depends on: nothing.
- [x] Files: `utils/encryptionutils.go`, `utils/encryptionutils_test.go` (new), `.claude/skills/verify/features/records.md`.
- [x] Change: return an error, not a panic, when the input is not hex, is shorter than two blocks, is not a multiple of the block size, or has invalid PKCS#7 padding.
- [x] Result: a corrupt row gives a 500 for that one request instead of a crash.
- [x] Unit: a table test covers each bad input and a round trip. Run `go test -fuzz=FuzzDecrypt -fuzztime=30s ./utils/`, and pass when no input panics.
- [x] Live: in a worktree, drive the Records feature file. Pass when every step gets its documented status.
- [x] Perf: n/a.
- Evidence: [#10](https://github.com/wickker/vault/pull/10), body and verifier comments. Landed through [#17](https://github.com/wickker/vault/pull/17). Reconciled 2026-12-03.

### PR 6: `docs(verify): end-of-phase sync of the verify skill`

- [x] Depends on: PRs 1 to 5.
- [x] Change: run `/maintain-verification-skill` in `vault` and land its fixes as their own PR. Done 2026-12-03 as #18: five source readers found no drift, a live pass drove every feature, and two cross-user doc lines were corrected.
- [x] Live: the skill drives every feature file once. Pass when every feature file's steps succeed at the PR's head. Done in #18: every step passed. An extra probe outside the feature files found [#19](https://github.com/wickker/vault/issues/19): an overlong category color gives 500, not 400. Still open.
- Evidence: [#18](https://github.com/wickker/vault/pull/18), body and verifier comments. Reconciled 2026-12-03.

## Phase 2: encryption in the browser

### PR 7: `feat(keys): store wrapped vault keys`

- [x] Depends on: PR 6.
- [x] Files: `db/schemas/v3.sql` (new), `db/queries/keys.sql` (new), `db/sqlc/*`, `openapi/openapi.yaml`, `openapi/*.gen.go` (regenerated with `make server` and `make models`), `services/keys.go` (new), `keys_contract_test.go` (new), `.claude/skills/verify/features/keys.md` (new), `.claude/skills/verify/features/README.md`, `.claude/skills/verify/scripts/journeys/keys.sh` (new), `.claude/skills/verify/SKILL.md`, `.github/scripts/check-docs.sh`.
- [x] Change: a `user_keys` table with `clerk_user_id` as its primary key, `version` (1), `wrapped_key_password`, `wrapped_key_recovery`, `kdf_salt` (all `BYTEA`), `kdf_params` (`JSONB`), and timestamps. `GET /keys` returns the caller's bundle or 404. `POST /keys` creates it once, and returns 409 if a bundle exists. `PUT /keys/password` replaces `wrapped_key_password`, `kdf_salt`, and `kdf_params`, leaves `wrapped_key_recovery` alone, and returns 404 when there is no bundle. The OpenAPI schema checks the shape, so any other shape, unknown fields included, gets 400. The server never sees a key in plaintext.
- [x] Result: the frontend can store and fetch a key bundle.
- [x] Unit: `go build ./... && go vet ./... && go test ./...`. `keys_contract_test.go` runs 12 bodies through the real validator.
- [x] Live: as user A, `POST /keys` returns 201, and a second `POST` returns 409. User B gets 404 on `GET /keys` for A's data, and B's own `GET /keys` returns 404 until B creates a bundle. The database row holds the exact bytes that the client sent. A's `PUT /keys/password` with a new salt stores the new salt, parameters, and password copy, and the recovery copy is unchanged.
- [x] Perf: n/a.
- [x] Bundle format: fixed in `.claude/skills/verify/features/keys.md` on `release/security-redesign`. PR 9 must produce exactly that.
- Evidence: [#14](https://github.com/wickker/vault/pull/14), body and verifier comments. Reconciled 2026-12-03.

### PR 8: `feat(api): accept client-encrypted names and values`

- [x] Depends on: PR 7.
- [x] Files: `db/schemas/v4.sql` (new), `db/queries/{categories,items,records}.sql`, `db/sqlc/*`, `openapi/openapi.yaml`, `openapi/*.gen.go`, `services/{categories,items,records,commons}.go`, `.claude/skills/verify/features/{categories,items,records,README}.md`, `.claude/skills/verify/scripts/journeys/client-encrypted.sh` (new), `.claude/skills/verify/SKILL.md`.
- [x] Change: add `enc_version` (1 or 2, default 1, optional in `POST` and `PUT` bodies, returned on reads) to `categories`, `items`, and `records`. Widen `name` to `TEXT COLLATE "unicode"`, with a check that keeps version 1 names at 255 characters. For version 2 rows, the server stores and returns `name` and `value` exactly as sent and never calls `utils.Encrypt` or `utils.Decrypt`. Version 1 rows behave as before. A `PUT` sets the row's version, and mixed versions are allowed. For version 2 rows, `search_phrase` passes every row and `order_by=name_*` sorts by ciphertext, so the client filters and sorts.
- [x] Result: the API serves both versions side by side.
- [x] Unit: `go build ./... && go vet ./... && go test ./...`.
- [x] Live: create a version 2 record with an opaque value through `api.sh`. Pass when the database value equals the sent string byte for byte and a read returns it unchanged. Then run the version 1 Records feature file, and pass when every step gets its documented status.
- [x] Perf: n/a.
- Evidence: [#15](https://github.com/wickker/vault/pull/15), body and verifier comments. Reconciled 2026-12-03.

### PR 9: `feat(crypto): add the vault key module`

- [x] Depends on: nothing. PR 7's bundle format must match before PR 10.
- [x] Files: `src/crypto/*` (new), `package.json` (adds Vitest and an Argon2id WASM library), `vite.config.ts`.
- [x] Change: functions that generate a vault key, derive a key from the master password with Argon2id (at least 19 MiB, 2 passes, 1 lane, as the starting point from OWASP), wrap and unwrap with AES-GCM through WebCrypto, encrypt and decrypt a field with additional data that binds the user, table, row ID, field, and version, create and parse a recovery key of 128 random bits, and generate a new 16-byte salt for every password copy it wraps.
- [x] Result: no UI change.
- [x] Unit: `yarn vitest run` covers round trips, a wrong password that fails to unwrap, swapped additional data that fails to decrypt, and the Argon2id test vector from RFC 9106.
- [x] Live: n/a. No screen uses the module yet.
- [x] Perf: done 2026-12-03 on #20: 19 ms unthrottled, 78 ms at 4x throttle (M3, Chrome 155, median of 7), so the defaults stay. Metric is the time to derive and unwrap at the chosen parameters. Probe it in Chrome with CPU throttling at 4x through the frontend verify skill's browser session. Measure that baseline first. Fail above 3 seconds, and if it fails, lower the memory cost and record the new parameters.

### PR 10: `feat(keys): master password setup and recovery key`

- [x] Depends on: PRs 7 and 9.
- [x] Files: `src/components/Keys/Setup/*` (new), `src/services/index.ts`, `src/@types/keys.ts` (new), `src/hooks/queries/useKeys.ts` (new), `src/App.tsx`, `package.json` (adds `@zxcvbn-ts/core`), the frontend feature map.
- [x] Change: a signed-in user with no key bundle sees a setup screen. The user picks a master password that the strength meter accepts. The app shows the recovery key, and the user must type it back before setup finishes. The app then calls `POST /keys`.
- [x] Result: a new user cannot reach the dashboard until a key bundle exists.
- [x] Unit: `yarn build` and `yarn vitest run`.
- [x] Live: with the frontend verify skill, sign in as a new test user. Pass when the dashboard is unreachable before setup, a weak password is refused, a wrong recovery key retype is refused, the row in `user_keys` exists after setup, and no network request body contains the master password or the recovery key.
- [x] Perf: n/a beyond PR 9.
- [ ] Review gate: the owner reviews the setup screens before merge.
- [x] Screen spec: build to the explainer page's "New screens" handles, and add `keys-setup.md` to the frontend feature map, driven by those handles.

### PR 11: `feat(keys): unlock screen and in-memory key`

- [x] Depends on: PR 10.
- [x] Files: `src/components/Keys/Unlock/*` (new), `src/contexts/useVaultKeyContext/*` (new), `src/components/commons/AuthRequired/index.tsx`, the frontend feature map.
- [x] Change: after Clerk sign-in, the app asks for the master password and keeps the unwrapped vault key in React state only. The vault locks on reload, on sign-out, and after 15 minutes without input in the app. Bitwarden's web vault uses the same default and also locks on reload. The idle timeout comes from `VITE_AUTO_LOCK_SECONDS`, default 900, so the verify skill can set a short one in `.env.local`.
- [x] Result: the vault key never reaches `localStorage`, `sessionStorage`, IndexedDB, or a cookie.
- [x] Live: with the frontend verify skill, unlock as user A. Pass when a wrong password shows an error, the right one opens the dashboard, a reload shows the unlock screen, and a browser eval of all four storage areas finds no key material. Then, with `VITE_AUTO_LOCK_SECONDS=5`, pass when 6 idle seconds bring up the "Vault locked" screen.
- [ ] Review gate: yes.
- [x] Screen spec: build to the explainer page's "New screens" handles, and add `keys-unlock.md` to the frontend feature map, driven by those handles.

### PR 12: `feat(records): encrypt and decrypt in the browser`

- [x] Depends on: PRs 8 and 11.
- [x] Files: `src/services/index.ts`, `src/hooks/queries/*`, `src/@types/*`, `src/components/Main/Dashboard/*`, `src/components/Item/*`, `src/components/Categories/*`, the frontend feature map.
- [x] Change: every new or edited category, item, and record is sent as `enc_version` 2 with encrypted `name` and `value`. Reads decrypt version 2 rows. Search, the category filter, and sort run in the browser.
- [x] Result: the server receives and stores no plaintext for new data.
- [x] Live: with the frontend verify skill, create a category, an item, and a record as user A. Pass when the request bodies in the network log contain no plaintext, the database rows hold ciphertext with `enc_version = 2`, the UI shows the plaintext, and search finds the item.
- [x] Perf: done 2026-12-03 on #23: medians 811 and 829 ms with 200 v2 items against a PR 11 baseline of 686 and 926 ms, 4x throttle. Decrypting 200 items takes 6.2 ms; the API calls dominate. Metric is the time from opening the dashboard to the first render with 200 items, under 4x CPU throttling. Measure the PR 11 baseline first. Fail above twice the baseline or above 1 second.
- [ ] Review gate: yes.

### PR 13: `feat(migration): block v1 writes after a user has keys`

- [x] Depends on: PR 8.
- [x] Files: `services/*.go`, `db/queries/*.sql`, `openapi/openapi.yaml`, `openapi/*.gen.go`, the backend feature map.
- [x] Change: once a user has a key bundle, the API rejects version 1 writes from that user with 409. The 409 message tells the user to reload, such as `This version of Vault is out of date. Reload the app.`, because a stale PWA shows `err.response.data.message` as a toast. `GET /migration/status` returns the caller's count of version 1 rows. Version 1 reads keep working so that the browser can re-encrypt them.
- [x] Live: as a user with a bundle, a version 1 `POST /records` returns 409 and a version 2 one returns 201. `GET /migration/status` counts drop as rows move.

### PR 14: `fix(categories): give each user a real Default category`

- [x] Depends on: PR 12. Lands before the release that ships PR 3.
- [x] Why: the frontend lists a fake "Default" category with `id: 1` (`src/components/Main/Dashboard/index.tsx`, `src/components/Categories/index.tsx`). Row 1 belongs to one user. Before PR 3, saving an item to "Default" attached it to that user's category. Since PR 3, the API returns 404, so no other user can save to "Default". Found by the PR 10 live pass.
- [x] Files: frontend `src/components/Main/Dashboard/index.tsx`, `src/components/Categories/index.tsx`, the item modal, the setup flow, the frontend feature map. Backend a new `db/schemas/vN.sql` and the backend feature map.
- [x] Change: delete the fake `id: 1` category. When setup finishes, and on any later load where the user has no category, the browser creates a real "Default" category as version 2. Backend migration: for each user with items in a category another user owns, insert a version 1 "Default" category for that user and point those items at it. PR 15 re-encrypts it later. The migration only inserts and updates, so it needs no `DELETE`.
- [x] Owner check before the migration: count those items in Neon with the query the PR gives, as `neondb_owner`.
- [x] Live: on a fresh database, a new user finishes setup and saves an item to "Default". Pass when the item's category belongs to that user with `enc_version = 2`. Then seed an item for user B that points at user A's category, apply the migration, and pass when B's item points at B's own "Default" and A's category is unchanged.

### PR 15: `feat(migration): re-encrypt v1 data after unlock`

- [x] Depends on: PRs 12, 13 and 14.
- [x] Files: `src/components/Keys/Migration/*` (new), `src/hooks/queries/useMigration.ts` (new), the frontend feature map.
- [x] Change: after unlock, if `GET /migration/status` reports version 1 rows, the app reads each row, encrypts it, writes it as version 2, and reads it back to compare. It works one row at a time, so it can resume after a crash. Any row that fails the comparison is skipped and listed.
- [x] Live: seed version 1 data for a test user through `api.sh` before setup. Then run setup and unlock in the browser. Pass when every row ends with `enc_version = 2` and the UI shows the same names and values. Close the tab partway through, then unlock again, and pass when the migration finishes without duplicates.
- [ ] Review gate: yes.
- [x] Screen spec: build to the explainer page's "New screens" handles, and add `migration.md` to the frontend feature map, driven by those handles.

### PR 16: `feat(keys): recover with the recovery key`

- [x] Depends on: PR 11.
- [x] Files: `src/components/Keys/Recover/*` (new), `src/services/index.ts`, the frontend feature map.
- [x] Change: "Forgot master password" asks for the recovery key, unwraps the vault key, asks for a new master password, derives a new password key with a new random salt, and calls `PUT /keys/password`. Records are not re-encrypted.
- [x] Live: recover as a test user. Pass when the new password unlocks, the old password fails, every record still decrypts, and `user_keys.kdf_salt` differs from before.
- [ ] Review gate: yes.
- [x] Screen spec: build to the explainer page's "New screens" handles, and add `keys-recover.md` to the frontend feature map, driven by those handles.

### PR 17: `fix(pwa): check for app updates while the app stays open`

- [x] Depends on: none. Lands before the release that ships PR 13.
- [x] Why: `registerType: 'autoUpdate'` is already on, but the browser only checks for a new service worker on a page load. An installed PWA that resumes from the background keeps running old code. Once PR 13 ships, an old client that sends version 1 writes for a user with keys gets 409.
- [x] Files: `src/main.tsx`, `src/App.tsx`.
- [x] Change: move `registerSW({ immediate: true })` out of the `App` render body to module level in `src/main.tsx`. In `onRegisteredSW`, call `registration.update()` every hour and on each `visibilitychange` to visible.
- [x] Live: build and serve the app, open it, then build a new version. Hide and show the tab. Pass when the app reloads into the new build without a manual refresh.
  - Verified 2026-12-04 at 904d203: `pwa-update.sh` PASS. A c0eff9f client reaches the new build on one plain reload. With text typed, no sw.js check runs over 16 s and a resume. Once the field is cleared, a resume reloads into the new build. A tab loading a release still reloads other open tabs, the same as on main and documented under "Limits". The gate test fails with the gate removed. vitest 73, lint, build and check-docs are clean.

### PR 18: `docs(verify): end-of-phase sync of both verify skills`

- [x] Depends on: PRs 13 to 17.
- [x] Change: run `/maintain-verification-skill` in each repo and land each one's fixes as its own PR.
- [x] Renumbering: PRs 13 to 20 were renumbered on 2026-12-03. Committed verify docs still use the old numbers, such as recovery as "PR 15" and the verifier gate as "PR 17" in vault's `features/keys.md`. Change them to the new numbers.
  - Verified 2026-12-04: backend [wickker/vault#22](https://github.com/wickker/vault/pull/22) at 6ba2ec4, frontend [wickker/vaultfrontend#28](https://github.com/wickker/vaultfrontend/pull/28) at 1b264bc. No old PR numbers remain. New `journeys/keys-recover-v1.sh` drives recovery with version 1 rows left and passes; it fails when its row count or its recovery step is broken. Backend keys, migration and the other journeys pass, and check-docs and CI are green.

### PR 19: `feat(keys): verifier gate on key replacement`

- [ ] Depends on: PR 16.
- [ ] Change: at setup the browser derives two verifiers with HKDF, one from the password key and one from the recovery key, and sends both. The server stores a hash of each. `PUT /keys/password` requires either verifier: the password one for a password change, the recovery one for recovery. Failed checks are rate-limited per user. Item and category deletes stay ungated soft deletes.
- [ ] Live: a session that has a valid Clerk token but a wrong verifier gets 403 on `PUT /keys/password`, and the stored bundle is unchanged.
- [ ] Also fix (backend): a request that fails OpenAPI validation gets a plain "internal error" body with no request ID, but the docs say every 500 carries one. Return a 400 with `openapi.Error` and the `X-Request-Id`, through the same error helper as the handlers. PR 19 adds the verifier fields to `PUT /keys/password`, so a bad body there hits this path. Found by the PR 18 sync.
- [ ] Also fix (frontend): when the `GET /keys` query fails, the unlock screen spins forever. Show an error toast and a Retry button instead of the spinner.
- [ ] Live: a `PUT /keys/password` with a malformed body gets 400 with a JSON `message` and an `X-Request-Id` header. With the API stopped, `/unlock` shows the toast and Retry, and Retry loads the screen once the API is back.

## Phase 3: remove server-side encryption

### PR 20: `chore(crypto): delete server-side encryption and ENCRYPTION_KEY`

- [ ] Depends on: PR 15, and `GET /migration/status` reports zero version 1 rows for every user for 30 days. The 30 days cover Neon's longest history window, which keeps old CBC ciphertext.
- [ ] Change: delete `utils.Encrypt`, `utils.Decrypt`, the version 1 code paths, and `EncryptionKey` from `config/config.go`. Then the owner deletes `ENCRYPTION_KEY` from Railway.
- [ ] Live: the full backend and frontend feature maps pass with `ENCRYPTION_KEY` unset.

## Standalone fixes

### PR 21: `fix(server): run Gin in release mode outside dev`

- [ ] Depends on: nothing. Branch from `main` and target `main`, apart from the security stack.
- [ ] Change: in `setupGin` in `main.go`, call `gin.SetMode(gin.ReleaseMode)` before `gin.Default()` unless `envCfg.IsDev()`. A `GIN_MODE` variable, when set, still wins. Production then runs in release mode even if the Railway variable is removed.
- [ ] Before merging: confirm Railway's `ENV` is set to something other than `dev`, because `ENV` defaults to `dev` and the fix keys off it. Read it in the Railway dashboard, and leave the other variables unread.
- [ ] Unit: a test that `setupGin` with `ENV=prod` leaves `gin.Mode()` at `release`, and with `ENV=dev` at `debug`.
- [ ] Live: after the Railway deploy, the logs show no `[GIN-debug]` lines and `GET /` still returns 200.

## What stays unproven

- The Argon2id parameters on real low-end phones. PR 9 measures a throttled desktop Chrome only.
- Dormant users who never sign in after PR 15 keep version 1 rows, and they block PR 20. The plan has no answer for them yet. Options are to email them, or to set a deadline and delete their data.
- A hostile host that serves modified frontend JavaScript can still read secrets at unlock. This plan does not cover that threat.
