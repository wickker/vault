# Categories

A user groups items into categories. Each category has a name and a color. The user can create, list, update, and delete categories.

## Sub-features

- `cat-create`: Create a category with `name` and `color`.
- `cat-list`: List the user's categories.
- `cat-update`: Change the name or the color.
- `cat-delete`: Soft-delete a category that has no items.
- `cat-enc-version`: `enc_version` 2 stores and returns the name exactly as sent. A request without `enc_version` is version 1. Every response carries the row's `enc_version`.

## How to get to it (user POV)

- The user adds, edits, and deletes categories on the frontend. The category filter on the item list reads the same list.

## Driving it with api.sh

Preconditions:

- `doctor.sh` exits with 0.

Steps:

- **Create.** Run `scripts/api.sh a good POST /categories '{"name":"Banks","color":"#00aaff"}'`. The status is `201`, and the body has an `id`.
- **List.** Run `scripts/api.sh a good GET /categories`. The status is `200`, and the array contains `Banks`.
- **Update.** Run `scripts/api.sh a good PUT /categories/<id> '{"name":"Money","color":"#111111"}'`. The status is `200`. List the categories again, and the list shows `Money`.
- **Delete.** Run `scripts/api.sh a good DELETE /categories/<id>`. The status is `204`, and the list no longer shows the category.
- **Check the soft delete.** Run `docker exec vault-verify-pg psql -U vault -d vault -tAc "select deleted_at is not null from categories where id=<id>"`. The output is `t`.
- **Delete again.** Run the same `DELETE` a second time. The status is `404` and the body is `{"message":"not found"}`. A `PUT` on the deleted category gets the same 404.

## Gotchas

- A category that still has items cannot be deleted. The API returns 409 with `"category still has items associated with it"`. Delete or move the items first.
- A name is `TEXT COLLATE "unicode"`. A version 1 name over 255 characters breaks a check constraint and gets 500, as the old `VARCHAR(255)` did. A version 2 name has no limit. An empty name fails the OpenAPI validation with 400 before any handler runs.
- `journeys/client-encrypted.sh` drives version 2 categories, items, and records together. A `PUT` sets the row's `enc_version` to the one it sends.
- A user who has a key bundle gets `409` on a version 1 create or update of categories. A write without `enc_version` counts as version 1. See [Migration](./migration.md).
