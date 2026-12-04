# Vault security redesign plan

## Status: released 2026-12-04, three PRs left

- PRs 0 to 18 are merged and released to production on 2026-12-04. The [shipped PRs](#shipped-prs) table links each one.
- Left to do: PR 19 (verifier gate), PR 20 (delete server-side encryption), PR 21 (Gin release mode), the owner tasks, and the open bug [wickker/vault#19](https://github.com/wickker/vault/issues/19).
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
| 19 | both | Verifier gate on `PUT /keys/password` | 16 (merged) | yes |
| 20 | vault | `chore(crypto): delete server-side encryption and ENCRYPTION_KEY` | 15 (merged), and zero v1 rows for 30 days | |
| 21 | vault | `fix(server): run Gin in release mode outside dev` | none, targets `main` | |

The vault verify instance uses fixed port 9000 and the container name `vault-verify-pg`. Only one live check can run at a time, across both repos and all worktrees. Before a live check, list the other Claude sessions and tell them you are using port 9000.

### PR 19: `feat(keys): verifier gate on key replacement`

- [ ] Depends on: PR 16.
- [ ] Change: at setup the browser derives two verifiers with HKDF, one from the password key and one from the recovery key, and sends both. The server stores a hash of each. `PUT /keys/password` requires either verifier: the password one for a password change, the recovery one for recovery. Failed checks are rate-limited per user. Item and category deletes stay ungated soft deletes.
- [ ] Live: a session that has a valid Clerk token but a wrong verifier gets 403 on `PUT /keys/password`, and the stored bundle is unchanged.
- [ ] Also fix (backend): a request that fails OpenAPI validation gets a plain "internal error" body with no request ID, but the docs say every 500 carries one. Return a 400 with `openapi.Error` and the `X-Request-Id`, through the same error helper as the handlers. PR 19 adds the verifier fields to `PUT /keys/password`, so a bad body there hits this path. Found by the PR 18 sync.
- [ ] Also fix (frontend): when the `GET /keys` query fails, the unlock screen spins forever. Show an error toast and a Retry button instead of the spinner.
- [ ] Live: a `PUT /keys/password` with a malformed body gets 400 with a JSON `message` and an `X-Request-Id` header. With the API stopped, `/unlock` shows the toast and Retry, and Retry loads the screen once the API is back.
- [ ] Review gate: the owner reviews before merge.

### PR 20: `chore(crypto): delete server-side encryption and ENCRYPTION_KEY`

- [ ] Depends on: PR 15, and `GET /migration/status` reports zero version 1 rows for every user for 30 days. The 30 days cover Neon's longest history window, which keeps old CBC ciphertext.
- [ ] Change: delete `utils.Encrypt`, `utils.Decrypt`, the version 1 code paths, and `EncryptionKey` from `config/config.go`. Then the owner deletes `ENCRYPTION_KEY` from Railway.
- [ ] Live: the full backend and frontend feature maps pass with `ENCRYPTION_KEY` unset.

### PR 21: `fix(server): run Gin in release mode outside dev`

- [ ] Depends on: nothing. Branch from `main` and target `main`, apart from the security stack.
- [ ] Change: in `setupGin` in `main.go`, call `gin.SetMode(gin.ReleaseMode)` before `gin.Default()` unless `envCfg.IsDev()`. A `GIN_MODE` variable, when set, still wins. Production then runs in release mode even if the Railway variable is removed.
- [ ] Before merging: confirm Railway's `ENV` is set to something other than `dev`, because `ENV` defaults to `dev` and the fix keys off it. Read it in the Railway dashboard, and leave the other variables unread.
- [ ] Unit: a test that `setupGin` with `ENV=prod` leaves `gin.Mode()` at `release`, and with `ENV=dev` at `debug`.
- [ ] Live: after the Railway deploy, the logs show no `[GIN-debug]` lines and `GET /` still returns 200.

### Open bug

[wickker/vault#19](https://github.com/wickker/vault/issues/19): an overlong category color gives 500, not 400. The PR 6 live pass found it.

## What stays unproven

- The Argon2id parameters on real low-end phones. PR 9 measured a throttled desktop Chrome only.
- A hostile host that serves modified frontend JavaScript can still read secrets at unlock. This plan does not cover that threat.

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
- **Errors.** Every handler 4XX and 5XX goes through the helpers in `services/responses.go`. A handler 5XX says `internal error (request ID <id>)`. Every 401 says `unauthorized`. PR 19 brings OpenAPI validation failures onto the same path.
- **PWA updates.** The app checks for a new service worker every hour and when the tab becomes visible. Without that, an installed PWA kept running old code and its version 1 writes got 409.

## Decisions

- No database backups, no server escrow of keys, and no scheduled rotation of keys or the Neon password. The owner reset the Neon password in November 2026.
- Vault serves many users, because Clerk sign-up is open to anyone.
- The PWA `registerType: 'autoUpdate'` change waits for the frontend pruning pass. It is out of this plan.
- **Salt: one per master password, stored on the server.** Argon2id's salt is 16 random bytes in `user_keys.kdf_salt`, returned by `GET /keys`. It is not a secret. A password change or a recovery sends a new random salt with the new password copy. Record fields use a fresh AES-GCM nonce per encryption, never the salt. The recovery key is 128 random bits, so it goes through HKDF with no salt and no Argon2id.
- **Screen spec: `security-redesign-hifis.html`.** It fixes each screen's route, copy, accessible names, test ids, and layout. The frontend verify skill's feature files drive the screens by those handles. A change to a handle updates the hifis and the feature file in the same PR. PRs 10, 11, 15 and 16 were built to the explainer's earlier "New screens" section, which was not to scale.
- **Verifier gate: yes, on key replacement only.** The owner agreed on 2026-12-02. `PUT /keys/password` requires a value that the browser derives from the master password or the recovery key. It stops a stolen Clerk session from overwriting the wrapped keys and locking the owner out. It does not stop a hostile server. Bitwarden and Proton check a password proof on the server for key and account changes. No major vendor re-prompts for a single item delete by default, and Vault's deletes are already soft. Export runs in the browser, so a server check can't gate it. PR 19 holds it.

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
