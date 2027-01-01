# Categories

A user groups items into categories. Each category has a name and a color. The user can create, list, update, and delete categories.

## Sub-features

- `cat-create`: Create a category with `name` and `color`. Proof: `journeys/smoke.sh` step `create-category`.
- `cat-list`: List the user's categories. Proof: `TestDBListsHoldOnlyTheCallersRows`, and `smoke.sh` steps `list-categories` and `b-lists-categories`.
- `cat-update`: Change the name or the color. Proof: `smoke.sh` step `update-category`, which reads the new name and color back from the database, `TestDBOtherUsersRowsAreNotFound` for another user's category, and `TestDBDeletesAreSoft` for a deleted one.
- `cat-delete`: Soft-delete a category that has no items. Proof: `TestDBCategoryWithItemsCannotBeDeleted` and `TestDBDeletesAreSoft`, and `smoke.sh` steps `delete-category` and the `deleted_at` check after it.
- `cat-default-migration`: `db/schemas/v05.sql` gives every user whose live items point at another user's category a version 1 "Default" (`#F4C578`) and repoints those items at it. It only inserts and updates, and a second run changes nothing.
- `cat-enc-version`: `enc_version` 2 stores and returns the name exactly as sent. A write without `enc_version` is version 1 and gets 409. `enc_version` 3 gets 400 from the OpenAPI enum. Every response carries the row's `enc_version`. Proof: `TestDBVersionTwoBytesAreStoredAsSent`, `TestDBVersionOneWritesGet409AndChangeNothing`, and `TestDBVersionOneRowsReadAsStored` for a version 1 row. `smoke.sh` steps `enc-version-3` (400) and `version-1-write` (409) prove the validator and the 409 body over HTTP.

`cat-default-migration` and the color length have no test or journey. Drive them with the steps below.

## How to get to it (user POV)

- The user adds, edits, and deletes categories on the frontend. The category filter on the item list reads the same list.

## Driving it with api.sh

Preconditions:

- `doctor.sh` exits with 0.

Steps:

- **Create.** Run `scripts/api.sh a good POST /categories '{"name":"Banks","color":"#00aaff","enc_version":2}'`. The status is `201`, and the body has an `id`.
- **List.** Run `scripts/api.sh a good GET /categories`. The status is `200`, and the array contains `Banks`.
- **Update.** Run `scripts/api.sh a good PUT /categories/<id> '{"name":"Money","color":"#111111","enc_version":2}'`. The status is `200`. List the categories again, and the list shows `Money`.
- **Delete.** Run `scripts/api.sh a good DELETE /categories/<id>`. The status is `204`, and the list no longer shows the category.
- **Check the soft delete.** Run `docker exec vault-verify-pg psql -U vault -d vault -tAc "select deleted_at is not null from categories where id=<id>"`. The output is `t`.
- **Color too long.** Run `scripts/api.sh a good POST /categories '{"name":"long","color":"###############################","enc_version":2}'` (31 characters). The status is `400` from the OpenAPI validator, and no row is written. The same body on `PUT /categories/<id>` gets `400` too. A 30-character color still gets `201`.
- **Delete again.** Run the same `DELETE` a second time. The status is `404` and the body is `{"message":"not found"}`. A `PUT` on the deleted category gets the same 404.
- **Default migration.** Read the owner's count first: `select count(*) as items, count(distinct i.clerk_user_id) as users from items i join categories c on c.id = i.category_id where i.deleted_at is null and c.clerk_user_id <> i.clerk_user_id`. Seed with `psql` (the API refuses the write): `update items set category_id=<A's category> where id=<B's item>`. Apply with `docker exec -i vault-verify-pg psql -U vault -d vault -v ON_ERROR_STOP=1 < db/schemas/v05.sql`. The count reads `0|0`, B's item points at B's own "Default" (`enc_version` 1), A's category row is unchanged, and a second run changes nothing.

## Gotchas

- A category that still has items cannot be deleted. The API returns 409 with `"category still has items associated with it"`. Delete or move the items first.
- A name is `TEXT COLLATE "unicode"`. A version 2 name has no limit. A version 1 write gets 409 before it reaches the database, so the 255-character check constraint on version 1 rows is no longer reachable through the API. An empty name fails the OpenAPI validation with 400 before any handler runs.
- `journeys/smoke.sh` creates and updates a version 2 category, item and record together. A `PUT` sets the row's `enc_version` to the one it sends.
- A write with `enc_version` 1, or with no `enc_version`, gets `409` for every user, with or without a key bundle. `services/encversion_db_test.go` proves it, against a real Postgres, for create and update on categories, items, records and record types, and that no row changes. `journeys/smoke.sh` drives one live case, a `POST /categories`.
- Before PR 14 the frontend listed a fake "Default" with id 1. Items saved to it attached to whichever user owned row 1. The frontend now creates a real version 2 "Default" for each user, and `v05.sql` repairs the old rows. `v05.sql` reuses a live version 1 category the user already named "Default". Items whose `category_id` has no row, and soft-deleted items, are not touched.
