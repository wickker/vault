-- name: DeleteRecords :many
UPDATE records
SET deleted_at = NOW()
FROM items
WHERE records.item_id = items.id
AND records.item_id = $1
AND items.clerk_user_id = $2
AND records.deleted_at IS NULL
RETURNING records.*;

-- name: ListRecordsByItemId :many
SELECT records.id, records.name, records.value
FROM records
INNER JOIN items ON items.id = records.item_id
WHERE records.item_id = $1
AND items.clerk_user_id = $2
AND records.deleted_at IS NULL
ORDER BY records.name;

-- name: CreateRecord :one
INSERT INTO records (name, value, item_id)
VALUES ($1, $2, $3)
RETURNING *;

-- name: UpdateRecord :one
UPDATE records
SET name = $1, value = $2
FROM items
WHERE records.item_id = items.id
AND records.id = $3
AND items.clerk_user_id = $4
AND records.deleted_at IS NULL
AND items.deleted_at IS NULL
RETURNING records.*;

-- name: DeleteRecord :one
UPDATE records
SET deleted_at = NOW()
FROM items
WHERE records.item_id = items.id
AND records.id = $1
AND items.clerk_user_id = $2
AND records.deleted_at IS NULL
RETURNING records.*;
