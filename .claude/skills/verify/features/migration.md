# Migration

Users move their data from server-side encryption (version 1) to browser encryption (version 2). Once a user has a key bundle, the server refuses that user's version 1 writes, so a stale client cannot add new version 1 rows. The browser reads `GET /migration/status` to see how much is left, then rewrites each version 1 row as version 2.

## Sub-features

- `mig-block`: A create or update of a category, item or record with `enc_version` 1, or with no `enc_version`, gets `409 {"message":"This version of Vault is out of date. Reload the app."}` when the caller has a row in `user_keys`. Nothing is written. The check lives in `VaultService.writeBlocked` in `services/migration.go` and runs before any other work in each write handler.
- `mig-no-bundle`: A caller with no bundle writes version 1 as before.
- `mig-reads`: Version 1 reads keep working for every user.
- `mig-status`: `GET /migration/status` returns `{"categories":N,"items":N,"records":N,"total":N}`, the caller's live version 1 rows. Soft-deleted rows, rows of soft-deleted items, and other users' rows do not count. A `PUT` with `enc_version` 2 moves a row out of the count, and a soft delete removes it.

## How to get to it (user POV)

- The frontend calls `GET /migration/status` after unlock (plan PR 15) and sends users with version 1 rows to `/migrate`, where the browser rewrites each row as version 2. A stale PWA shows the 409 `message` as a toast.

## Driving it with api.sh

Preconditions:

- `doctor.sh` exits with 0. The journey deletes both test users' `user_keys` rows when it starts and ends, so it needs no empty table, and `keys.sh` runs after it.

Run the journey:

```bash
.claude/skills/verify/scripts/journeys/migration.sh
```

It writes `migration.txt` to the evidence folder and exits with 0 when every step passes. It does these steps:

- **No bundle.** A and B create and update version 1 rows. Each user's status equals its baseline plus its own rows, and `GET /migration/status` with no token gets 401.
- **Block.** A creates a bundle. Version 1 creates (with and without `enc_version`) and updates of categories, items and records get the 409 above. The row counts and names are unchanged, and the status is unchanged.
- **Reads.** A still reads its categories and its version 1 records.
- **Version 2.** A creates and updates a category, item and record as version 2 and gets 201 and 200. The status gains no version 1 row.
- **Isolation.** B, with no bundle, still creates a version 1 record. B's counts include only B's rows.
- **Drop.** A rewrites two records, an item and a category as version 2, and soft-deletes a version 1 category. After each call the status falls by one in that field.
- **Check against the database.** After each status call, the counts equal a SQL count of the caller's live version 1 rows.
- **Logs.** `server.log` contains no value that was sent.

## Gotchas

- The block looks at the request's `enc_version`, not at the stored row. A `PUT` that sets version 2 on a version 1 row is the migration path and passes.
- `keys.sh` leaves a bundle for A and B. Any later version 1 write as A or B gets 409. Run version 1 journeys before it, or run `down.sh` and `up.sh`.
- `PUT` and `DELETE` of a row the caller does not own still return 404. The block runs first for a user with a bundle, so a version 1 `PUT` on someone else's row returns 409 and not 404.
