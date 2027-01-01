-- name: ListRecordTypesByUser :many
SELECT rt.id, rt.name, rt.is_hidden, rt.enc_version, COUNT(i.id)::int AS record_count
FROM record_types rt
LEFT JOIN records r ON r.record_type_id = rt.id AND r.deleted_at IS NULL
LEFT JOIN items i ON i.id = r.item_id AND i.deleted_at IS NULL AND i.clerk_user_id = rt.clerk_user_id
WHERE rt.clerk_user_id = $1
AND rt.deleted_at IS NULL
GROUP BY rt.id
ORDER BY rt.id;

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
