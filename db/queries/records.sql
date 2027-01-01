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
SELECT records.id, records.name, records.value, records.enc_version,
       rt.id AS type_id, rt.name AS type_name, rt.is_hidden AS type_is_hidden, rt.enc_version AS type_enc_version
FROM records
INNER JOIN items ON items.id = records.item_id
LEFT JOIN record_types rt ON rt.id = records.record_type_id AND rt.clerk_user_id = items.clerk_user_id
WHERE records.item_id = @item_id
AND items.clerk_user_id = @clerk_user_id
AND records.deleted_at IS NULL
ORDER BY records.name;

-- name: CreateRecord :one
WITH created AS (
    INSERT INTO records (name, value, item_id, enc_version, record_type_id)
    SELECT @name, @value, @item_id, @enc_version, sqlc.narg(record_type_id)::int
    WHERE sqlc.narg(record_type_id)::int IS NULL OR EXISTS (
        SELECT 1 FROM record_types o
        WHERE o.id = sqlc.narg(record_type_id)::int
        AND o.clerk_user_id = @clerk_user_id
        AND o.deleted_at IS NULL
    )
    RETURNING *
)
SELECT created.id, created.name, created.value, created.enc_version,
       rt.id AS type_id, rt.name AS type_name, rt.is_hidden AS type_is_hidden, rt.enc_version AS type_enc_version
FROM created
LEFT JOIN record_types rt ON rt.id = created.record_type_id AND rt.clerk_user_id = @clerk_user_id;

-- name: UpdateRecord :one
WITH updated AS (
    UPDATE records
    SET name = @name, value = @value, enc_version = @enc_version,
    record_type_id = CASE WHEN @set_record_type::bool THEN sqlc.narg(record_type_id)::int ELSE records.record_type_id END
    FROM items
    WHERE records.item_id = items.id
    AND records.id = @id
    AND items.clerk_user_id = @clerk_user_id
    AND records.deleted_at IS NULL
    AND items.deleted_at IS NULL
    -- A deleted type is allowed only on the record that already has it, so that record stays editable.
    AND (sqlc.narg(record_type_id)::int IS NULL OR EXISTS (
        SELECT 1 FROM record_types o
        WHERE o.id = sqlc.narg(record_type_id)::int
        AND o.clerk_user_id = @clerk_user_id
        AND (o.deleted_at IS NULL OR o.id = records.record_type_id)
    ))
    RETURNING records.*
)
SELECT updated.id, updated.name, updated.value, updated.enc_version,
       rt.id AS type_id, rt.name AS type_name, rt.is_hidden AS type_is_hidden, rt.enc_version AS type_enc_version
FROM updated
LEFT JOIN record_types rt ON rt.id = updated.record_type_id AND rt.clerk_user_id = @clerk_user_id;

-- name: DeleteRecord :one
UPDATE records
SET deleted_at = NOW()
FROM items
WHERE records.item_id = items.id
AND records.id = $1
AND items.clerk_user_id = $2
AND records.deleted_at IS NULL
RETURNING records.*;
