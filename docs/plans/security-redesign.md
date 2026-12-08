# Vault security redesign plan

## Status: done 2026-12-08

- Every PR in this plan is merged and deployed. The [shipped PRs](#shipped-prs) table links each one.
- Two owner tasks remain: 2FA on the dashboards, and MFA in Clerk.
- The explainer and the screens live in Brain at `Wiki/Personal/Projects/Vault/`: `security-redesign-explainer.html` and `security-redesign-hifis.html`. The "Plans and design files" section of `CLAUDE.md` says how plans and their HTML are kept.

### The production release

1. Neon restore branch `pre-security-redesign-2026-12-04` was created first. It expires on 2026-12-11, and it holds version 1 ciphertext that only the old `ENCRYPTION_KEY` opens. The owner keeps a copy of that key until then.
2. `v3.sql`, `v4.sql` and `v5.sql` ran on Neon `main` as `neondb_owner`. `v5.sql` reported INSERT 4, UPDATE 47.
3. [wickker/vault#23](https://github.com/wickker/vault/pull/23) merged `release/security-redesign` into `main`. Railway deployed 5ba61bc.
4. [wickker/vaultfrontend#29](https://github.com/wickker/vaultfrontend/pull/29) merged `release/security-redesign` into `main`. Sevalla deployed 4a24f3a.

At release, production had 150 live version 1 rows across 5 Clerk users. Later on 2026-12-04 the owner's account finished migrating, and the owner had every other user's rows soft-deleted (12 rows; Clerk accounts left as they are). Live version 1 rows reached zero that day.

### After the release

1. 2026-12-06: PR 21 put production Gin in release mode. The deploy logs show no `[GIN-debug]` lines.
2. 2026-12-07: `v6.sql` ran on Neon `main` as `neondb_owner`, then PR 19a merged.
3. 2026-12-08: PR 19b merged. The owner unlocked once with the new frontend, and the owner's bundle then had its verifier.
4. 2026-12-08: with the owner's yes, every soft-deleted row on Neon `main` was hard-deleted as `neondb_owner`: 47 records, 30 items and 6 categories. Zero version 1 rows of any kind remained.
5. 2026-12-08: PR 20 merged without the plan's 30-day wait (see Decisions), and `ENCRYPTION_KEY` was deleted from Railway.

## Owner tasks outside the PRs

- [ ] Turn on 2FA for the Railway, Neon, Clerk dashboard, and GitHub accounts.
- [ ] In the Clerk dashboard, allow users to add MFA, and turn it on for your own account.
- [x] Neon role `vault_app` has only `SELECT`, `INSERT`, and `UPDATE` on the app tables, plus `USAGE` on their sequences. Default privileges give it the same on new tables owned by `neondb_owner`. Railway's `DATABASE_URL` uses it. Done 2026-12-02. Two rules follow from it: apply migrations as `neondb_owner`, and keep every delete soft, because the app role has no `DELETE`.

### Fixed bug

[wickker/vault#19](https://github.com/wickker/vault/issues/19): an overlong category color gave 500, not 400. Fixed by [wickker/vault#25](https://github.com/wickker/vault/pull/25) on 2026-12-05.

## What stays unproven

- The Argon2id parameters on real low-end phones. PR 9 measured a throttled desktop Chrome only.
- A hostile host that serves modified frontend JavaScript can still read secrets at unlock. This plan does not cover that threat.
- A bundle made before the verifier gate has no verifier until its owner next unlocks or recovers. In that window a stolen Clerk session can set its own verifier and replace the password copy. The owner then can't unlock with the master password. The recovery key still unwraps the vault key, but the recover flow can't save a new password, because the stored verifier is the attacker's. Nothing short of a database edit restores the password path. The owner's bundle closed this window on 2026-12-08. Another user's old bundle stays open to it until that user unlocks.

## What the redesign changed

Before the redesign, the server encrypted every record value with one key from `ENCRYPTION_KEY`. Anyone who held the database and that key could read every user's secrets. Now:

- The browser encrypts record values and the names of records, items, and categories before they leave the device. The server stores only ciphertext.
- Each user has a random vault key. The server stores two wrapped copies of it. A key from the user's master password (Argon2id) wraps one copy. A recovery key that the user saves at setup wraps the other copy.
- A forgotten master password is recoverable with the recovery key. Losing both is not recoverable. That is the cost of a server that cannot read secrets.
- A hardening pass fixed the `azp` hole, logs that could leak plaintext, ownership errors that returned 500, and a legacy decrypt that could panic.
- The server holds no encryption key. PR 20 deleted `ENCRYPTION_KEY` and the server-side encryption code.
- Replacing the password copy of the vault key needs a verifier that only the master password or the recovery key can produce, so a stolen Clerk session can't lock the owner out.

### How the pieces fit

- **Key bundle.** `user_keys` holds one row per `clerk_user_id`: `wrapped_key_password`, `wrapped_key_recovery`, `kdf_salt`, `kdf_params`, and `verifier_hash`. `GET /keys` returns the caller's bundle with `has_verifier`, never the hash, or 404. `POST /keys` creates it once and returns 409 if one exists. `PUT /keys/password` replaces the password copy, salt, and parameters, and leaves the recovery copy alone. The bundle format is fixed in `.claude/skills/verify/features/keys.md`.
- **Verifier.** The browser derives it from the raw vault key: `HKDF-SHA256(ikm = vault key, salt = empty, info = "vault-key-v1:verifier")`, 32 bytes, sent as base64. The server stores `SHA-256(verifier)`. Once a bundle has a verifier, `PUT /keys/password` must carry the same one, or it gets 403 and the bundle stays unchanged. A bundle without one takes the first verifier sent, from `PUT /keys/password` or `PUT /keys/verifier`. `PUT /keys/verifier` returns 204 when it sets the verifier or gets the stored one again, 409 for a different one, and 404 with no bundle. The browser sends it at setup, after an unlock of a bundle without one, and at recovery.
- **Row versions.** `categories`, `items`, and `records` carry `enc_version`. The server stores and returns rows exactly as sent, so search, the category filter, and sort run in the browser. Every write must be version 2. A version 1 write, or one with no version, gets 409 and a message that tells the user to reload. Version 1 rows from before the redesign are gone from production. `GET /migration/status` returns the caller's count of version 1 rows. After unlock, the browser re-encrypts any version 1 row it finds as version 2.
- **Field encryption.** Each field uses AES-GCM with a fresh nonce. The additional data binds the user, table, row ID, field, and version.
- **Argon2id.** At least 19 MiB, 2 passes, and 1 lane, the OWASP starting point. Deriving and unwrapping took 19 ms unthrottled and 78 ms at 4x CPU throttle (M3, Chrome 155, median of 7), so the defaults stayed.
- **Lock.** The unwrapped vault key lives in React state only. The vault locks on reload, on sign-out, and after 15 minutes without input, the same default as Bitwarden's web vault. `VITE_AUTO_LOCK_SECONDS` sets the idle timeout, default 900.
- **Errors.** Every handler 4XX and 5XX goes through the helpers in `services/responses.go`. A handler 5XX says `internal error (request ID <id>)`. Every 401 says `unauthorized`. A request that fails OpenAPI validation gets 400 `invalid request`, and an unknown path gets 404 `not found`, both as `openapi.Error`.
- **PWA updates.** The app checks for a new service worker every hour and when the tab becomes visible. Without that, an installed PWA kept running old code and its version 1 writes got 409.

## Decisions

- No database backups, no server escrow of keys, and no scheduled rotation of keys or the Neon password. The owner reset the Neon password in November 2026.
- Vault serves many users, because Clerk sign-up is open to anyone.
- The PWA `registerType: 'autoUpdate'` change waits for the frontend pruning pass. It is out of this plan.
- **Salt: one per master password, stored on the server.** Argon2id's salt is 16 random bytes in `user_keys.kdf_salt`, returned by `GET /keys`. It is not a secret. A password change or a recovery sends a new random salt with the new password copy. Record fields use a fresh AES-GCM nonce per encryption, never the salt. The recovery key is 128 random bits, so it goes through HKDF with no salt and no Argon2id.
- **Screen spec: `security-redesign-hifis.html`.** It fixes each screen's route, copy, accessible names, test ids, and layout. The frontend verify skill's feature files drive the screens by those handles. A change to a handle updates the hifis and the feature file in the same PR. PRs 10, 11, 15 and 16 were built to the explainer's earlier "New screens" section, which was not to scale.
- **Verifier gate: yes, on key replacement only.** The owner agreed on 2026-12-02. `PUT /keys/password` requires a value that only the master password or the recovery key can produce (see the next entry for how it is derived). It stops a stolen Clerk session from overwriting the wrapped keys and locking the owner out. It does not stop a hostile server. Bitwarden and Proton check a password proof on the server for key and account changes. No major vendor re-prompts for a single item delete by default, and Vault's deletes are already soft. Export runs in the browser, so a server check can't gate it.
- **Verifier: one, derived from the vault key.** The owner approved it on 2026-12-06. It replaces the two-verifier design (one from the password key, one from the recovery key). Every flow that sends the verifier (setup, unlock, recovery) holds the raw vault key at that moment, so one verifier proves what two would. It never changes, because a password change rewraps the same vault key. The two-verifier design had to rotate the password verifier on every password change and store two hashes. A stolen Clerk session has neither the password nor the recovery key, so it can't derive either version.
- **No rate limit on the verifier check.** Decided 2026-12-06. The verifier is 32 bytes derived from the vault key, so guessing it is as hard as guessing an AES-256 key, and a limit of 5 tries changes nothing. A wrong password or recovery key fails in the browser before any request, so only a client without the vault key ever gets 403. A limiter would add code, an in-memory count that resets on deploy and splits across instances, and a 429 screen, for no security. Each 403 is still logged with `user_id`.
- **Verifier backfill: set once, first write wins.** The server has nothing from before the verifier gate to check a backfilled verifier against, so it accepts the first one, from `PUT /keys/verifier` or `PUT /keys/password`. The alternative was forcing every existing user through setup again, which loses their data. The owner approved it on 2026-12-06. Sending the stored verifier again returns 204, not 409, so a retried call after a lost reply succeeds (2026-12-08).
- **PR 20 without the 30-day wait.** The owner decided on 2026-12-08. The 30 days were meant to cover Neon's history window, but the vault project keeps 6 hours of history. The owner was the only user with live rows, every soft-deleted row was hard-deleted first, and the owner's bundle had its verifier. The restore branch is the one remaining copy of version 1 ciphertext.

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
| 19a | vault | `feat(keys): verifier gate on key replacement` | [wickker/vault#27](https://github.com/wickker/vault/pull/27), then [wickker/vault#28](https://github.com/wickker/vault/pull/28) for the 204 |
| 19b | vaultfrontend | `feat(keys): send the key verifier, retry a failed key load` | [wickker/vaultfrontend#34](https://github.com/wickker/vaultfrontend/pull/34) |
| 20 | vault | `chore(crypto): delete server-side encryption and ENCRYPTION_KEY` | [wickker/vault#30](https://github.com/wickker/vault/pull/30) |
| 21 | vault | `fix(server): run Gin in release mode outside dev` | [wickker/vault#26](https://github.com/wickker/vault/pull/26) |

PRs 1 to 18 merged into `release/security-redesign` in each repo, and the release PRs above took them to `main`. PRs 19a to 21 targeted `main` directly.
