# Key bundle

Each user has one key bundle: two wrapped copies of a random vault key, plus what the browser needs to unwrap the password copy. The browser does all the crypto. The server checks the shape, stores the bytes, and returns them unchanged. It never sees the vault key, the master password, or the recovery key.

## Sub-features

- `keys-get`: Read the caller's bundle. 404 until the caller creates one.
- `keys-create`: Create the bundle once. A second create gets 409.
- `keys-replace-password`: Replace the password copy, its salt, and its KDF parameters. The recovery copy stays. The frontend uses this for a password change and for recovery.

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

Wrapping, all in the browser:

- Vault key: 32 random bytes.
- Password copy: the wrapping key is Argon2id(master password as UTF-8, `kdf_salt`, `kdf_params`). The AES-GCM additional data is the ASCII string `vault-key-v1:password`.
- Recovery copy: the recovery key is 16 random bytes. The wrapping key is HKDF-SHA256 with the recovery key as input, an empty salt, and the info string `vault-key-v1:recovery`. The AES-GCM additional data is `vault-key-v1:recovery`.
- A password change or a recovery sends a new random `kdf_salt` with the new password copy.

The server stores `kdf_salt` and both copies as `BYTEA`, `kdf_params` as `JSONB`, and `version` as `SMALLINT`, in `user_keys`, keyed by `clerk_user_id`. There is no delete.

## How to get to it (user POV)

- No screen uses it yet. Plan PR 10 adds the setup screen that calls `POST /keys`, PR 11 the unlock screen that calls `GET /keys`, and PR 15 recovery, which calls `PUT /keys/password`.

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

To drive one call by hand, build a bundle with `openssl rand 60 | openssl base64 -A` for each wrapped key and `openssl rand 16 | openssl base64 -A` for the salt.

## Gotchas

- Once a user has a bundle, version 1 writes by that user get 409. See [Migration](./migration.md). Run any journey that writes version 1 rows as A or B before `keys.sh`.
- `openssl rand -base64 60` wraps its output at 64 characters. The newline breaks the 80-character pattern and gets 400. Use `openssl rand 60 | openssl base64 -A`.
- The journey needs an empty `user_keys` table. Run `down.sh` and `up.sh` before you run it again.
- `PUT /keys/password` has no proof that the caller knows the old password or the recovery key. Any valid Clerk session can replace the password copy. Plan PR 17 adds that check.
- Postgres `encode(..., 'base64')` inserts a newline every 76 characters. Compare in hex.
