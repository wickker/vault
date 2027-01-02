# Items

An item is one entry in the vault, such as "Gmail". It belongs to a category and holds records. The user can create items, list them with search, filter, and sort, update them, and delete them.

## Sub-features

- `item-create`: Create an item with `name` and `category_id`. The category must be the caller's own and not deleted. Proof: `TestDBDeletesAreSoft` (deleted category gets 404), `TestDBOtherUsersRowsAreNotFound` (another user's category gets 404), and `journeys/smoke.sh` step `create-item`.
- `item-list`: List items. `order_by` is required. `search_phrase` and `category_id` are optional. Proof: `TestDBListsHoldOnlyTheCallersRows`, and `smoke.sh` step `list-items`, which sends all three.
- `item-search`: `search_phrase` matches any part of a version 1 name and ignores case. Version 2 items always match. Proof: `TestDBVersionOneRowsReadAsStored` (a prefix in the same case, and a phrase that matches nothing), and `smoke.sh` step `list-items` with a phrase no name holds. No test sends a phrase from the middle of a name or in another case. To drive one, seed a version 1 item with `psql` as `smoke.sh` does.
- `item-update`: Change the name or the category. The new category must be the caller's own and not deleted. Proof: `smoke.sh` step `update-item`, which reads the new name back from the database, and `TestDBOtherUsersRowsAreNotFound` and `TestDBDeletesAreSoft` for another user's or a deleted category. No test or journey moves the owner's item to another category. Drive it with the Update step below.
- `item-delete`: Soft-delete the item and all of its records in one transaction. Proof: `TestDBDeletingAnItemDeletesItsRecords` and `TestDBDeletesAreSoft`, and `smoke.sh` step `delete-item`. That step runs after `delete-record`, so only the Go test proves the cascade.
- `item-date`: Every response with an item sends `created_at` as RFC 3339 in UTC with 6 decimal places, such as `2026-12-13T11:06:39.926610Z`. Safari can't parse Go's default time text, and the frontend sorts these dates as text, so the width is fixed. Proof: `TestDBItemDatesAreFixedWidthRFC3339` (create, update and list).
- `item-enc-version`: `enc_version` 2 stores and returns the name exactly as sent. A write without `enc_version` is version 1 and gets 409. Every response carries the row's `enc_version`. Proof: `TestDBVersionTwoBytesAreStoredAsSent` and `TestDBVersionOneWritesGet409AndChangeNothing`.

## How to get to it (user POV)

- The home list on the frontend has a search box, a category filter, and a sort menu. The user can also add, edit, and delete an item.

## Driving it with api.sh

Preconditions:

- `doctor.sh` exits with 0, and user A has a category with ID `<cat>`.

Steps:

- **Create.** Run `scripts/api.sh a good POST /items '{"name":"Gmail","category_id":<cat>,"enc_version":2}'`. The status is `201`.
- **Search.** Run `scripts/api.sh a good GET '/items?order_by=name_asc&search_phrase=gma'`. The status is `200`, and the list contains `Gmail`. With `search_phrase=zzz`, the list still contains `Gmail`, because the server cannot read a version 2 name.
- **Filter and sort.** Run `scripts/api.sh a good GET '/items?order_by=created_at_desc&category_id=<cat>'`. The list has only items in that category, newest first.
- **Update.** Create a second category `<cat2>`, then run `scripts/api.sh a good PUT /items/<id> '{"name":"Google","category_id":<cat2>,"enc_version":2}'`. The status is `200`. `GET '/items?order_by=name_asc&category_id=<cat2>'` lists the item as `Google`, and the same call with `<cat>` no longer lists it.
- **Delete.** Run `scripts/api.sh a good DELETE /items/<id>`. The status is `204`, and the item is no longer in the list.
- **Check the soft delete.** Query `items` and `records` with `docker exec vault-verify-pg psql`. The item row has `deleted_at` set. To see the cascade, add a record to the item with `POST /records` before the delete. Each of its record rows then has `deleted_at` set too.
- **Delete again.** Run the same `DELETE` a second time. The status is `404` and the body is `{"message":"not found"}`.

## Gotchas

- `order_by` is required. A call without it gets 400 from the OpenAPI validation. That is not a bug in the handler.
- A `category_id` that is deleted, does not exist, or belongs to another user gets `404 {"message":"not found"}` on create and update. The insert and the update select the category in SQL, so no row means 404.
- `nullIfZeroInt4` in `services/pgtypes.go` treats a `category_id` of 0 as no category in the `GET /items` filter only. Create and update pass it through, so 0 gets 404 like any missing category.
- Search runs `ILIKE '%phrase%'` on version 1 names in SQL. Version 1 rows can only exist from before the redesign or from a SQL seed. Version 2 items always pass the search, because the server cannot read their names, so the frontend filters them. `order_by=name_*` sorts version 2 names by their ciphertext, so the frontend sorts them too. `category_id` still filters in SQL for both versions.
- A version 2 name has no length limit. A version 1 write never reaches the database, so the 255-character check constraint on version 1 rows is no longer reachable through the API.
- A 500 body is `{"message":"internal error (request ID <id>)"}`. It never holds SQL or other library error text. The same ID is in the `X-Request-Id` header and the server log.
- A write with `enc_version` 1, or with no `enc_version`, gets `409` for every user, with or without a key bundle. `services/encversion_db_test.go` proves it, against a real Postgres, for create and update on categories, items, records and record types, and that no row changes. `journeys/smoke.sh` drives one live case, a `POST /categories`.
