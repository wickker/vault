-- name: CreateItem :one
INSERT INTO items (name, clerk_user_id, category_id, enc_version)
SELECT @name::text, @clerk_user_id::text, categories.id, @enc_version::smallint
FROM categories
WHERE categories.id = @category_id
AND categories.clerk_user_id = @clerk_user_id
AND categories.deleted_at IS NULL
RETURNING *;

-- name: DeleteItem :one
UPDATE items
SET deleted_at = NOW()
WHERE id = $1
AND clerk_user_id = $2
AND deleted_at IS NULL
RETURNING *;

-- name: GetItem :one
SELECT id, name, enc_version
FROM items
WHERE id = $1
AND clerk_user_id = $2
AND deleted_at IS NULL;

-- name: ListItemsByUser :many
SELECT id, name, created_at, category_id, enc_version
FROM items
WHERE clerk_user_id = $1
AND (name ILIKE sqlc.narg('name') OR sqlc.narg('name') IS NULL OR enc_version = 2)
AND (category_id = sqlc.narg('category_id') OR sqlc.narg('category_id') IS NULL)
AND deleted_at IS NULL
ORDER BY
CASE
WHEN @order_by::text = 'name_desc' THEN name
END DESC,
CASE
WHEN @order_by::text = 'created_at_desc' THEN created_at
END DESC,
CASE
WHEN @order_by::text = 'name_asc' THEN name
END ASC,
CASE
WHEN @order_by::text = 'created_at_asc' THEN created_at
END ASC;

-- name: ListItemsByCategory :many
SELECT id
FROM items
WHERE category_id = $1
AND clerk_user_id = $2
AND deleted_at IS NULL;

-- name: UpdateItem :one
UPDATE items
SET name = $1,
category_id = $2,
enc_version = $5
WHERE items.id = $3
AND items.clerk_user_id = $4
AND items.deleted_at IS NULL
AND EXISTS (
SELECT 1
FROM categories
WHERE categories.id = $2
AND categories.clerk_user_id = $4
AND categories.deleted_at IS NULL
)
RETURNING *;