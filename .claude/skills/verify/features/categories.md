# Categories

A user groups items into categories. Each category has a name and a color. The user can create, list, update, and delete categories.

## Sub-features

- `cat-create`: Create a category with `name` and `color`.
- `cat-list`: List the user's categories.
- `cat-update`: Change the name or the color.
- `cat-delete`: Soft-delete a category that has no items.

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

- A category that still has items cannot be deleted. At commit 7eed43b, the API returns 500 with `"category still has items associated with it"`. Delete or move the items first.
- A name is `VARCHAR(255) COLLATE "unicode"`. An empty name fails the OpenAPI validation with 400 before any handler runs.
