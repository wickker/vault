-- name: ListRecordTypesByUser :many
SELECT id, name, is_hidden, enc_version
FROM record_types
WHERE clerk_user_id = $1
AND deleted_at IS NULL
ORDER BY id;

-- name: CreateRecordType :one
INSERT INTO record_types (name, is_hidden, clerk_user_id, enc_version)
VALUES ($1, $2, $3, $4)
RETURNING *;

-- name: UpdateRecordType :one
UPDATE record_types
SET name = $1,
is_hidden = $2
WHERE id = $3
AND clerk_user_id = $4
AND deleted_at IS NULL
RETURNING *;

-- name: DeleteRecordType :one
UPDATE record_types
SET deleted_at = NOW()
WHERE id = $1
AND clerk_user_id = $2
AND deleted_at IS NULL
RETURNING *;
