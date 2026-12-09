# Key bundle

Each user has one key bundle: two wrapped copies of a random vault key, plus what the browser needs to unwrap the password copy. The browser does all the crypto. The server checks the shape, stores the bytes, and returns them unchanged. It never sees the vault key, the master password, or the recovery key.

## Sub-features

- `keys-get`: Read the caller's bundle. 404 until the caller creates one.
- `keys-create`: Create the bundle once. A second create gets 409.
- `keys-replace-password`: Replace the password copy, its salt, and its KDF parameters. The recovery copy stays. The frontend uses this for recovery. Once the bundle has a verifier, the call must carry it.
- `keys-verifier`: Set the bundle's verifier with `PUT /keys/verifier`. The first write wins. Sending the same verifier again gets 204, and a different one gets 409.

## Bundle format, version 1

The frontend crypto module (plan PR 9) must produce exactly this. `openapi/openapi.yaml` (`KeyBundle`, `KdfParams`, `KdfSalt`, `WrappedKey`) enforces the shape, and the request validator returns 400 for anything else, including unknown fields.

| Field | Content | Wire form |
| --- | --- | --- |
| `version` | `1` | JSON integer. Any other value gets 400. |
| `kdf_params.algorithm` | `"argon2id"`, Argon2 version 0x13, 32-byte output | JSON string |
| `kdf_params.memory_kib` | Default 19456 (19 MiB, OWASP). Allowed 7168 to 1048576. | JSON integer |
| `kdf_params.iterations` | Default 2. Allowed 1 to 16. | JSON integer |
| `kdf_params.parallelism` | Default 1. Allowed 1 to 8. | JSON integer |
| `kdf_salt` | 16 random bytes, the Argon2id salt for the password copy | Standard base64 with padding, 24 characters, canonical |
| `wrapped_key_password` | AES-256-GCM of the 32-byte vault key: 12-byte IV, then 32-byte ciphertext, then 16-byte tag (60 bytes) | Standard base64, 80 characters |
| `wrapped_key_recovery` | Same layout as the password copy | Standard base64, 80 characters |
| `verifier` (optional) | HKDF-SHA256 of the raw vault key, empty salt, info `vault-key-v1:verifier`, 32 bytes. Accepted by `POST /keys`, `PUT /keys/password` and `PUT /keys/verifier`. | Standard base64, 44 characters, canonical |

Wrapping, all in the browser:

- Vault key: 32 random bytes.
- Password copy: the wrapping key is Argon2id(master password as UTF-8, `kdf_salt`, `kdf_params`). The AES-GCM additional data is the ASCII string `vault-key-v1:password`.
- Recovery copy: the recovery key is 16 random bytes. The wrapping key is HKDF-SHA256 with the recovery key as input, an empty salt, and the info string `vault-key-v1:recovery`. The AES-GCM additional data is `vault-key-v1:recovery`.
- A password change or a recovery sends a new random `kdf_salt` with the new password copy.

The server stores `SHA-256(verifier)` in `verifier_hash` and never returns it. `GET /keys` and the other bundle replies carry `has_verifier` instead.

The server stores `kdf_salt` and both copies as `BYTEA`, `kdf_params` as `JSONB`, and `version` as `SMALLINT`, in `user_keys`, keyed by `clerk_user_id`. There is no delete.

## How to get to it (user POV)

- The frontend calls these routes. The setup screen (plan PR 10) calls `POST /keys`, the unlock screen (PR 11) calls `GET /keys`, and recovery (PR 16) calls `PUT /keys/password`. The unlock screen also calls `PUT /keys/verifier` to add a verifier to a bundle that has none.

## Driving it with api.sh

Preconditions:

- `doctor.sh` exits with 0, on a new database from `up.sh`.

Run the journey:

```bash
.claude/skills/verify/scripts/journeys/keys.sh
```

It writes `keys.txt` to the evidence folder and exits with 0 when every step passes. It does these steps:

- **No bundle.** `GET /keys` as A and as B gets `404 {"message":"not found"}`.
- **Bad shapes.** A 3-byte wrapped key, `version` 2, and an extra field each get 400, and B still has no bundle.
- **Create.** A's `POST /keys` with random bytes gets 201, and the body equals the sent bundle. A second `POST` gets `409 {"message":"key bundle already exists"}`. A's `GET /keys` returns the first bundle.
- **Stored bytes.** The `user_keys` row, read with `encode(..., 'hex')`, equals the hex of the bytes that A sent.
- **Isolation.** B's `GET /keys` and `PUT /keys/password` get 404, and A's row is unchanged.
- **Replace the password copy.** A's `PUT /keys/password` with a new salt, new KDF parameters, and a new password copy gets 200. The row holds the new values, the recovery copy is unchanged, and `updated_at` is set.
- **B's own bundle.** B creates and reads its own bundle. A's row is unchanged.
- **Logs.** `server.log` contains no salt or wrapped key that was sent.

The verifier gate has its own journey, `journeys/verifier.sh`. It runs before `keys.sh`, removes both bundles at start and end, and writes `verifier.txt`. These are its steps:

- **No bundle.** B's `PUT /keys/verifier` and `PUT /keys/password` get 404.
- **Create.** A's `POST /keys` with a verifier gets 201 with `has_verifier: true` and no field named for the hash. B's without one gets 201 with `has_verifier: false`. A's row holds the SHA-256 of the sent verifier.
- **Gate.** A's `PUT /keys/password` with a wrong, missing or B's verifier gets `403 {"message":"forbidden"}`. `GET /keys` and the row are the same before and after. The right verifier gets 200 and the row holds the new salt and password copy.
- **Backfill.** B's `PUT /keys/password` with no verifier gets 200 and `has_verifier` stays false. `PUT /keys/verifier` gets 204, the same verifier again gets 204 with the hash unchanged, a different one gets `409 {"message":"verifier already set"}` with the hash unchanged, then `PUT /keys/password` gets 403 without it and 200 with it. After B's row is deleted and recreated without a verifier, `PUT /keys/password` with one gets 200 and `has_verifier: true`.
- **Isolation.** A's `verifier_hash` is unchanged after all of B's calls, and B's calls with A's verifier get 403.
- **Error bodies.** A malformed `PUT /keys/password` body gets `400 {"message":"invalid request"}` with an `X-Request-Id` header. `GET /nope` gets `404 {"message":"not found"}`. `PUT /keys/verifier` with a 31-byte verifier or an extra field gets 400, and so does `POST /keys` with a `has_verifier` field.
- **Logs.** `server.log` contains no verifier or hash, and each 403 line has a user ID.

To drive one call by hand, build a bundle with `openssl rand 60 | openssl base64 -A` for each wrapped key and `openssl rand 16 | openssl base64 -A` for the salt.

## Gotchas

- The 409 for version 1 writes is about `enc_version` on categories, items and records, not the bundle `version`. It holds for every user, with or without a bundle. `services/encversion_db_test.go` proves it, against a real Postgres, for create and update on categories, items and records, and that no row changes. `journeys/client-encrypted.sh` drives one live case, a `POST /categories`.
- `openssl rand -base64 60` wraps its output at 64 characters. The newline breaks the 80-character pattern and gets 400. Use `openssl rand 60 | openssl base64 -A`.
- The journey needs an empty `user_keys` table. Run `down.sh` and `up.sh` before you run it again.
- A bundle with no `verifier_hash` (made before the gate, or by a client that sent none) is as open as before: any valid Clerk session can replace its password copy, or set the first verifier. The first verifier written wins, from `POST /keys`, `PUT /keys/verifier` or `PUT /keys/password`. Once set, it never changes.
- Postgres `encode(..., 'base64')` inserts a newline every 76 characters. Compare in hex.
