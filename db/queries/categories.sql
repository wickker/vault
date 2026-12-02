-- name: ListCategoriesByUser :many
SELECT id, name, color, enc_version
FROM categories
WHERE clerk_user_id = $1
AND deleted_at IS NULL
ORDER BY name;

-- name: CreateCategory :one
INSERT INTO categories (name, color, clerk_user_id, enc_version)
VALUES ($1, $2, $3, $4)
RETURNING *;

-- name: UpdateCategory :one
UPDATE categories
SET name = $1,
color = $2,
enc_version = $5
WHERE id = $3
AND clerk_user_id = $4
AND deleted_at IS NULL
RETURNING *;

-- name: DeleteCategory :one
UPDATE categories
SET deleted_at = NOW()
WHERE id = $1
AND clerk_user_id = $2
AND deleted_at IS NULL
RETURNING *;