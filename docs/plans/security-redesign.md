# Vault security redesign plan

## Status: released 2026-12-04, four PRs left

- PRs 0 to 18 are merged and released to production on 2026-12-04. The [shipped PRs](#shipped-prs) table links each one.
- Left to do: PRs 19a and 19b (verifier gate), PR 20 (delete server-side encryption, not before 2027-01-03), PR 21 (Gin release mode), and the owner tasks.
- The explainer and the screens live in Brain at `Wiki/Personal/Projects/Vault/`: `security-redesign-explainer.html` and `security-redesign-hifis.html`. The "Plans and design files" section of `CLAUDE.md` says how plans and their HTML are kept.

### The production release

1. Neon restore branch `pre-security-redesign-2026-12-04` was created first. It expires on 2026-12-11.
2. `v3.sql`, `v4.sql` and `v5.sql` ran on Neon `main` as `neondb_owner`. `v5.sql` reported INSERT 4, UPDATE 47.
3. [wickker/vault#23](https://github.com/wickker/vault/pull/23) merged `release/security-redesign` into `main`. Railway deployed 5ba61bc.
4. [wickker/vaultfrontend#29](https://github.com/wickker/vaultfrontend/pull/29) merged `release/security-redesign` into `main`. Sevalla deployed 4a24f3a.

At release, production had 150 live version 1 rows across 5 Clerk users. Later on 2026-12-04 the owner's account finished migrating, and the owner had every other user's rows soft-deleted (12 rows; Clerk accounts left as they are). Live version 1 rows reached zero that day, so PR 20's 30-day wait ends 2027-01-03.

## Owner tasks outside the PRs

- [ ] Turn on 2FA for the Railway, Neon, Clerk dashboard, and GitHub accounts.
- [ ] In the Clerk dashboard, allow users to add MFA, and turn it on for your own account.
- [ ] Set `GIN_MODE=release` in Railway's variables for the `vault` service, so production stops running Gin in debug mode before PR 21 lands. Found 2026-12-04 during the release: the Railway logs print Gin's debug route table and warnings.
- [x] Neon role `vault_app` has only `SELECT`, `INSERT`, and `UPDATE` on the app tables, plus `USAGE` on their sequences. Default privileges give it the same on new tables owned by `neondb_owner`. Railway's `DATABASE_URL` uses it. Done 2026-12-02. Two rules follow from it: apply migrations as `neondb_owner`, and keep every delete soft, because the app role has no `DELETE`.

## Remaining PRs

| PR | Repo | Title | Waits for | Review gate |
| --- | --- | --- | --- | --- |
| 19a | vault | `feat(keys): verifier gate on key replacement` | nothing, targets `main` | yes |
| 19b | vaultfrontend | `feat(keys): send the key verifier, retry a failed key load` | 19a merged and deployed, approved hifis | yes |
| 20 | vault | `chore(crypto): delete server-side encryption and ENCRYPTION_KEY` | zero v1 rows for 30 days: 2027-01-03 | |
| 21 | vault | `fix(server): run Gin in release mode outside dev` | none, targets `main` | |

19a and 21 are independent and both branch from `main`. They touch different files except `main.go`: 19a changes `errorHandler`, 21 changes `setupGin`. Whichever lands second rebases. 19b needs 19a's API in production, because the API rejects unknown body fields with 400. 20 waits on the calendar.

The vault verify instance uses fixed port 9000 and the container name `vault-verify-pg`. Only one live check can run at a time, across both repos and all worktrees. Before a live check, list the other Claude sessions and tell them you are using port 9000.

### PR 19: the verifier gate

PR 19 is split into 19a (API) and 19b (frontend), because each repo needs its own PR. It stops a stolen Clerk session from overwriting the password copy of the vault key and locking the owner out. It does not stop a hostile server.

**The verifier.** The browser derives it from the raw vault key: `HKDF-SHA256(ikm = vault key, salt = empty, info = "vault-key-v1:verifier")`, 32 bytes, sent as base64. The server stores `SHA-256(verifier)` in `user_keys.verifier_hash` and never returns it. The vault key never changes, so the verifier never changes either. Both ways to reach the vault key (the master password and the recovery key) yield the same verifier. A stolen Clerk session has neither. See Decisions for why this replaces the two-verifier design.

**The rule: a bundle's verifier is required once it has one.** A bundle made before PR 19 has a null `verifier_hash`. The first `PUT /keys/password` or `PUT /keys/verifier` that carries a verifier sets it, and from then on every `PUT /keys/password` must match it. Until then, the bundle is exactly as open as it is today. Requiring a verifier on a null-hash bundle would add nothing, because a stolen session could set one first and then pass the check. This rule also means the old frontend keeps working between the 19a and 19b deploys: it sends no verifier, and its bundles have none. The remaining window is in "What stays unproven".

### PR 19a: `feat(keys): verifier gate on key replacement`

- [ ] Depends on: nothing. Branch from `main`, target `main`.
- [ ] Files: `db/schemas/v6.sql`, `db/queries/keys.sql`, `db/sqlc/*` (generated), `openapi/openapi.yaml`, `openapi/*.gen.go` (generated), `services/keys.go`, a new `services/limiter.go`, `services/responses.go`, `main.go` (the validator options only), the verify skill's `features/keys.md`, its journeys, and "Known baseline" in its `SKILL.md`.
- [ ] Schema: `v6.sql` adds `verifier_hash BYTEA NULL` to `user_keys`. The `vault_app` role's table-level `UPDATE` covers the new column, because Postgres applies table-level grants to columns added later.
- [ ] API:
  - `KeyVerifier`: base64 of exactly 32 bytes.
  - `KeyBundle` (the response) gains `has_verifier: boolean`. `POST /keys` uses `KeyBundle` as its request body today, with `additionalProperties: false`, so it gets its own `CreateKeysRequest`: the bundle fields plus an optional `verifier`. The old frontend's zod schema strips unknown keys, so `has_verifier` in replies doesn't break it.
  - New `PUT /keys/verifier` with body `{verifier}`. It sets the hash only where it is null. 204 on success, 409 `verifier already set` if one is set, 404 with no bundle.
  - `PUT /keys/password` takes an optional `verifier`. One `UPDATE ... SET ..., verifier_hash = COALESCE(verifier_hash, $hash) WHERE clerk_user_id = $1 AND (verifier_hash IS NULL OR verifier_hash = $hash) RETURNING *` does the check and the write together. A missing verifier is a null `$hash`, which only matches a null-hash bundle. No row back: 404 if the user has no bundle, else 403 `forbidden`, and the bundle is unchanged.
- [ ] Rate limit: 5 failed verifier checks per user in 15 minutes. Only a 403 from `PUT /keys/password` counts as a failure. A 409 from `PUT /keys/verifier` tells the caller nothing it can use, so it doesn't count. The sixth attempt gets 429 `too many attempts` until the window ends, even with the right verifier. The lockout applies to `PUT /keys/password` only. The limiter is in memory in `VaultService`. Railway runs one instance, and a restart resets the counts. That's fine for a 256-bit verifier. The limit is defence in depth, not the barrier.
- [ ] Also fix: a request that fails OpenAPI validation gets 400 with Gin's default body, `{"error": "<validator text>"}`. That isn't the `openapi.Error` shape, and the text echoes the spec's patterns. Measured 2026-12-06; the `X-Request-Id` header is already set. The cause is that `main.go` calls `ginmiddleware.OapiRequestValidator` with no options, and `errorHandler` only sees the generated router's errors. Switch to `OapiRequestValidatorWithOptions` with an `ErrorHandler` that writes `openapi.Error` directly: 400 `invalid request`, and 404 `not found` for the path-not-found case the validator also routes there. The helpers in `services/responses.go` return values for the generated handlers and can't write to Gin, so don't route through them. Log the validator text as a field, never the body. Found by the PR 18 sync, which described the symptom wrongly.
- [ ] Logs: never log a verifier or its hash. Log `user_id` and the outcome.
- [ ] Unit: the limiter allows 5 failures, blocks the sixth, and resets after the window, with an injected clock.
- [ ] Live (vault verify skill, own worktree), each a journey with its pass predicate:
  - A new bundle with `verifier`: `GET /keys` shows `has_verifier: true` and no hash field. Without one (the old frontend): 201, and `has_verifier: false`.
  - Wrong verifier on `PUT /keys/password` gets 403, and a `GET /keys` before and after returns identical bytes.
  - Right verifier gets 200, and the new salt and password copy are stored.
  - Five wrong verifiers, then the right one, gets 429.
  - A bundle without a verifier: `PUT /keys/password` with no verifier gets 200 and `has_verifier` stays false. `PUT /keys/verifier` gets 204, and a second gets 409. Then `PUT /keys/password` with no verifier gets 403, and with the set one gets 200.
  - A second bundle without a verifier: `PUT /keys/password` with a verifier gets 200 and sets `has_verifier: true`.
  - User B's token never reads or changes user A's verifier state.
  - `PUT /keys/password` with a malformed body gets 400, `{"message": "invalid request"}`, and an `X-Request-Id` header. The body holds no validator text.
  - An unknown path under `/protected` gets 404 `{"message": "not found"}`.
- [ ] Before merge, the owner runs `v6.sql` on Neon `main` as `neondb_owner`. The column is additive, so the running API keeps working.
- [ ] Review gate: the owner reviews before merge.

### PR 19b: `feat(keys): send the key verifier, retry a failed key load`

- [ ] Depends on: 19a merged and deployed to Railway. The hifis below approved by the owner.
- [ ] Files: `src/crypto/bundle.ts`, `src/crypto/index.ts`, `src/crypto/crypto.test.ts`, `src/@types/` (key bundle schema), `src/services/index.ts`, `src/hooks/queries/` (the keys hook), `src/components/Keys/Setup/`, `src/components/Keys/Unlock/`, `src/components/Keys/Recover/`, a shared failed-load component, `src/components/commons/KeysRequired` (if approval item 5 passes), `src/App.tsx` (only if approval item 3b passes), the verify skill's `features/keys-*.md` and "Known baseline".
- [ ] Crypto: `createKeyBundle`, `unwrapWithPassword`, `unwrapWithRecoveryKey` and `resetPasswordWithRecoveryKey` also return the verifier, derived inside `finish()` while the raw key bytes exist. The vault key stays non-extractable. Delete `changePassword`: nothing calls it, and no screen changes the master password.
- [ ] Flows:
  - Setup sends `verifier` in `POST /keys`.
  - Unlock: when `has_verifier` is false, call `PUT /keys/verifier` after unwrapping. A failure doesn't block the unlock, and the next unlock tries again. A 409 means another session set a verifier between the `GET /keys` and this call. The global error toast shows the server's message, so the owner sees it. The other key mutations in `useKeys.ts` set `meta: { silent: true }`; this one must not.
  - Recover: send the verifier with `PUT /keys/password`. The API sets it if the bundle has none, so recovery needs no separate backfill call.
  - A 429 on recover shows the server's message in the R2 failure toast.
- [ ] Also fix: when `GET /keys` fails, every key route spins forever (hifi L-2). Show the failed-load state with a Retry button that refetches. Hifi frames: L-3, L-4 (only if the owner keeps the global toast, approval item 3a) and R2-g, in the 2026-12-06 approval block. If approval item 5 passes, `commons/KeysRequired` shows L-3 too, because a signed-in user lands on `/` first.
- [ ] Unit: the same vault key gives the same verifier through the password and the recovery key, and a different vault key gives a different one.
- [ ] Live (frontend verify skill, own worktree), checked against the hifi frames above, with each control compared to the same control elsewhere in the app:
  - Setup as a new user: the API then reports `has_verifier: true`.
  - Unlock a bundle without a verifier: `has_verifier` turns true and the vault opens.
  - Recover end to end: the new master password unlocks after a reload.
  - With the API stopped, each key route shows the failed-load frame. Retry with the API back loads the screen.
- [ ] Review gate: the owner reviews before merge.

### PR 20: `chore(crypto): delete server-side encryption and ENCRYPTION_KEY`

- [ ] Depends on: PR 15, and `GET /migration/status` reports zero version 1 rows for every user for 30 days. The 30 days cover Neon's longest history window, which keeps old CBC ciphertext. Live version 1 rows reached zero on 2026-12-04, so the earliest start is 2027-01-03.
- [ ] Change: delete `utils.Encrypt`, `utils.Decrypt`, the version 1 code paths, and `EncryptionKey` from `config/config.go`. Then the owner deletes `ENCRYPTION_KEY` from Railway.
- [ ] Live: the full backend and frontend feature maps pass with `ENCRYPTION_KEY` unset.

### PR 21: `fix(server): run Gin in release mode outside dev`

- [ ] Depends on: nothing. Branch from `main` and target `main`, apart from the security stack.
- [ ] Change: in `setupGin` in `main.go`, call `gin.SetMode(gin.ReleaseMode)` before `gin.Default()` unless `envCfg.IsDev()`. A `GIN_MODE` variable, when set, still wins. Production then runs in release mode even if the Railway variable is removed.
- [ ] Before merging: confirm Railway's `ENV` is set to something other than `dev`, because `ENV` defaults to `dev` and the fix keys off it. Read it in the Railway dashboard, and leave the other variables unread.
- [ ] Unit: a test that `setupGin` with `ENV=prod` leaves `gin.Mode()` at `release`, and with `ENV=dev` at `debug`.
- [ ] Live: after the Railway deploy, the logs show no `[GIN-debug]` lines and `GET /` still returns 200.

### Fixed bug

[wickker/vault#19](https://github.com/wickker/vault/issues/19): an overlong category color gave 500, not 400. Fixed by [wickker/vault#25](https://github.com/wickker/vault/pull/25) on 2026-12-05.

## What stays unproven

- The Argon2id parameters on real low-end phones. PR 9 measured a throttled desktop Chrome only.
- A hostile host that serves modified frontend JavaScript can still read secrets at unlock. This plan does not cover that threat.
- A bundle made before PR 19 has no verifier until its owner next unlocks or recovers. In that window a stolen Clerk session can set its own verifier and replace the password copy. The owner then can't unlock with the master password. The recovery key still unwraps the vault key, but the recover flow can't save a new password, because the stored verifier is the attacker's. The data stays readable through the recovery key, and nothing short of a database edit restores the password path. On 2026-12-04 only the owner's account had live rows. To keep the window short, the owner unlocks once right after 19b deploys, and the API then reports `has_verifier: true`.
- The rate limit lives in memory, so a deploy or restart resets it.

## What the redesign changed

Before the redesign, the server encrypted every record value with one key from `ENCRYPTION_KEY`. Anyone who held the database and that key could read every user's secrets. Now:

- The browser encrypts record values and the names of records, items, and categories before they leave the device. The server stores only ciphertext.
- Each user has a random vault key. The server stores two wrapped copies of it. A key from the user's master password (Argon2id) wraps one copy. A recovery key that the user saves at setup wraps the other copy.
- A forgotten master password is recoverable with the recovery key. Losing both is not recoverable. That is the cost of a server that cannot read secrets.
- A hardening pass fixed the `azp` hole, logs that could leak plaintext, ownership errors that returned 500, and a legacy decrypt that could panic.
- `ENCRYPTION_KEY` goes once every user has migrated. That is PR 20.

### How the pieces fit

- **Key bundle.** `user_keys` holds one row per `clerk_user_id`: `wrapped_key_password`, `wrapped_key_recovery`, `kdf_salt`, and `kdf_params`. `GET /keys` returns the caller's bundle or 404. `POST /keys` creates it once and returns 409 if one exists. `PUT /keys/password` replaces the password copy, salt, and parameters, and leaves the recovery copy alone. The bundle format is fixed in `.claude/skills/verify/features/keys.md`.
- **Two row versions.** `categories`, `items`, and `records` carry `enc_version`. Version 1 rows are encrypted by the server with `utils.Encrypt`. The server stores and returns version 2 rows exactly as sent, so search, the category filter, and sort run in the browser.
- **Migration.** Once a user has a key bundle, the API rejects version 1 writes from that user with 409 and a message that tells the user to reload. Version 1 reads keep working. `GET /migration/status` returns the caller's count of version 1 rows. After unlock, the browser re-encrypts version 1 rows one at a time as version 2, reads each back to compare, and lists any row it skips.
- **Field encryption.** Each field uses AES-GCM with a fresh nonce. The additional data binds the user, table, row ID, field, and version.
- **Argon2id.** At least 19 MiB, 2 passes, and 1 lane, the OWASP starting point. Deriving and unwrapping took 19 ms unthrottled and 78 ms at 4x CPU throttle (M3, Chrome 155, median of 7), so the defaults stayed.
- **Lock.** The unwrapped vault key lives in React state only. The vault locks on reload, on sign-out, and after 15 minutes without input, the same default as Bitwarden's web vault. `VITE_AUTO_LOCK_SECONDS` sets the idle timeout, default 900.
- **Errors.** Every handler 4XX and 5XX goes through the helpers in `services/responses.go`. A handler 5XX says `internal error (request ID <id>)`. Every 401 says `unauthorized`. PR 19a brings OpenAPI validation failures onto the same path.
- **PWA updates.** The app checks for a new service worker every hour and when the tab becomes visible. Without that, an installed PWA kept running old code and its version 1 writes got 409.

## Decisions

- No database backups, no server escrow of keys, and no scheduled rotation of keys or the Neon password. The owner reset the Neon password in November 2026.
- Vault serves many users, because Clerk sign-up is open to anyone.
- The PWA `registerType: 'autoUpdate'` change waits for the frontend pruning pass. It is out of this plan.
- **Salt: one per master password, stored on the server.** Argon2id's salt is 16 random bytes in `user_keys.kdf_salt`, returned by `GET /keys`. It is not a secret. A password change or a recovery sends a new random salt with the new password copy. Record fields use a fresh AES-GCM nonce per encryption, never the salt. The recovery key is 128 random bits, so it goes through HKDF with no salt and no Argon2id.
- **Screen spec: `security-redesign-hifis.html`.** It fixes each screen's route, copy, accessible names, test ids, and layout. The frontend verify skill's feature files drive the screens by those handles. A change to a handle updates the hifis and the feature file in the same PR. PRs 10, 11, 15 and 16 were built to the explainer's earlier "New screens" section, which was not to scale.
- **Verifier gate: yes, on key replacement only.** The owner agreed on 2026-12-02. `PUT /keys/password` requires a value that only the master password or the recovery key can produce (see the next entry for how it is derived). It stops a stolen Clerk session from overwriting the wrapped keys and locking the owner out. It does not stop a hostile server. Bitwarden and Proton check a password proof on the server for key and account changes. No major vendor re-prompts for a single item delete by default, and Vault's deletes are already soft. Export runs in the browser, so a server check can't gate it. PR 19 holds it.
- **Verifier: one, derived from the vault key.** Proposed 2026-12-06, waiting for the owner's yes. It replaces the two-verifier design (one from the password key, one from the recovery key). Every flow that sends the verifier (setup, unlock, recovery) holds the raw vault key at that moment, so one verifier proves what two would. It never changes, because a password change rewraps the same vault key. The two-verifier design had to rotate the password verifier on every password change and store two hashes. A stolen Clerk session has neither the password nor the recovery key, so it can't derive either version.
- **Verifier backfill: set once, first write wins.** The server has nothing from before PR 19 to check a backfilled verifier against, so it accepts the first one, from `PUT /keys/verifier` or `PUT /keys/password`. The alternative was forcing every existing user through setup again, which loses their data. Proposed 2026-12-06 with the entry above.

## Shipped PRs

Each PR's body and verifier comments hold its files, checks, and evidence. PRs 13 to 20 were renumbered into landing order on 2026-12-03, so PR bodies and comments older than that may use other numbers.

| PR | Repo | Title | Merged as |
| --- | --- | --- | --- |
| 0 | vault | `test(verify): PR 0, add verify skill and docs drift check` | [wickker/vault#8](https://github.com/wickker/vault/pull/8) |
| 1 | vault | `fix(auth): match azp exactly and reject an empty azp` | [wickker/vault#9](https://github.com/wickker/vault/pull/9) |
| 2 | vault | `refactor(logging): log fields, never request bodies` | [wickker/vault#17](https://github.com/wickker/vault/pull/17), reviewed in [wickker/vault#11](https://github.com/wickker/vault/pull/11) |
| 3 | vault | `fix(services): check ownership in SQL and return 404` | [wickker/vault#17](https://github.com/wickker/vault/pull/17), reviewed in [wickker/vault#12](https://github.com/wickker/vault/pull/12) |
| 4 | vault | `refactor(services): one error response helper with generic messages` | [wickker/vault#17](https://github.com/wickker/vault/pull/17), reviewed in [wickker/vault#13](https://github.com/wickker/vault/pull/13) |
| 5 | vault | `fix(utils): validate length and padding in legacy Decrypt` | [wickker/vault#17](https://github.com/wickker/vault/pull/17), reviewed in [wickker/vault#10](https://github.com/wickker/vault/pull/10) |
| 6 | vault | `docs(verify): end-of-phase sync of the verify skill` | [wickker/vault#18](https://github.com/wickker/vault/pull/18) |
| 7 | vault | `feat(keys): store wrapped vault keys` | [wickker/vault#14](https://github.com/wickker/vault/pull/14) |
| 8 | vault | `feat(api): accept client-encrypted names and values` | [wickker/vault#15](https://github.com/wickker/vault/pull/15) |
| 9 | vaultfrontend | `feat(crypto): add the vault key module` | [wickker/vaultfrontend#20](https://github.com/wickker/vaultfrontend/pull/20) |
| 10 | vaultfrontend | `feat(keys): master password setup and recovery key` | [wickker/vaultfrontend#21](https://github.com/wickker/vaultfrontend/pull/21) |
| 11 | vaultfrontend | `feat(keys): unlock screen and in-memory key` | [wickker/vaultfrontend#22](https://github.com/wickker/vaultfrontend/pull/22) |
| 12 | vaultfrontend | `feat(records): encrypt and decrypt in the browser` | [wickker/vaultfrontend#23](https://github.com/wickker/vaultfrontend/pull/23) |
| 13 | vault | `feat(migration): block v1 writes after a user has keys` | [wickker/vault#20](https://github.com/wickker/vault/pull/20) |
| 14 | both | `fix(categories): give each user a real Default category` | [wickker/vault#21](https://github.com/wickker/vault/pull/21), [wickker/vaultfrontend#24](https://github.com/wickker/vaultfrontend/pull/24) |
| 15 | vaultfrontend | `feat(migration): re-encrypt v1 data after unlock` | [wickker/vaultfrontend#25](https://github.com/wickker/vaultfrontend/pull/25) |
| 16 | vaultfrontend | `feat(keys): recover with the recovery key` | [wickker/vaultfrontend#26](https://github.com/wickker/vaultfrontend/pull/26) |
| 17 | vaultfrontend | `fix(pwa): check for app updates while the app stays open` | [wickker/vaultfrontend#27](https://github.com/wickker/vaultfrontend/pull/27) |
| 18 | both | `docs(verify): end-of-phase sync of both verify skills` | [wickker/vault#22](https://github.com/wickker/vault/pull/22), [wickker/vaultfrontend#28](https://github.com/wickker/vaultfrontend/pull/28) |

PRs 1 to 18 merged into `release/security-redesign` in each repo, and the release PRs above took them to `main`.
