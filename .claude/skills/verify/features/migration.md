# Migration

Users moved their data from server-side encryption (version 1) to browser encryption (version 2). The server holds no key now, so it refuses every version 1 write, with or without a key bundle. The browser reads `GET /migration/status` to see how much is left, then rewrites each version 1 row as version 2.

## Sub-features

- `mig-block`: A create or update of a category, item or record with `enc_version` 1, or with no `enc_version`, gets `409 {"message":"This version of Vault is out of date. Reload the app."}` for every user, whether or not the caller has a row in `user_keys`. Nothing is written. Each handler checks `enc_version` right after `getUser` and before any other work, so a missing user gets 401 first and a body that fails the OpenAPI validator gets 400 first.
- `mig-reads`: Version 1 rows are returned as stored, with `enc_version` 1. The server does not decrypt them.
- `mig-status`: `GET /migration/status` returns `{"categories":N,"items":N,"records":N,"total":N}`, the caller's live version 1 rows. Soft-deleted rows, records of soft-deleted items, and other users' rows do not count. A `PUT` with `enc_version` 2 moves a row out of the count, and a soft delete removes it.

## How to get to it (user POV)

- The frontend calls `GET /migration/status` after unlock and sends users with version 1 rows to `/migrate`, where the browser rewrites each row as version 2. A stale PWA shows the 409 `message` as a toast.

## Driving it with api.sh

Preconditions:

- `doctor.sh` exits with 0. The journey deletes both test users' `user_keys` rows when it starts and ends, so it needs no empty table, and `keys.sh` runs after it.

Run the journey:

```bash
.claude/skills/verify/scripts/journeys/migration.sh
```

It writes `migration.txt` to the evidence folder and exits with 0 when every step passes. It does these steps:

- **Seed.** The API no longer writes version 1, so the journey inserts version 1 categories, items and records for A and B with `psql`. Each user's status equals its baseline plus its own seeded rows, and `GET /migration/status` with no token gets 401.
- **No bundle.** A and B each send every version 1 write (create and update, with and without `enc_version`) and get the 409 above. The row counts and names are unchanged.
- **Bundle.** A creates a bundle and sends the same writes. They still get 409, and the status is unchanged.
- **Reads.** A still reads its categories and its version 1 records, as stored.
- **Version 2.** A creates and updates a category, item and record as version 2 and gets 201 and 200. The status gains no version 1 row.
- **Drop.** A rewrites two records, an item and a category as version 2, and soft-deletes a version 1 category. After each call the status falls by one in that field. B's counts do not move.
- **Check against the database.** After each status call, the counts equal a SQL count of the caller's live version 1 rows.
- **Logs.** `server.log` contains no value that was sent.

## Gotchas

- The block looks at the request's `enc_version`, not at the stored row. A `PUT` that sets version 2 on a version 1 row is the migration path and passes.
- The block runs before ownership checks, so a version 1 `PUT` on someone else's row returns 409, not 404.
- The server holds no key, so a version 1 row's stored value is returned as is. Seed version 1 rows with SQL.
