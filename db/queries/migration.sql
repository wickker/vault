-- name: GetMigrationStatus :one
SELECT
(SELECT COUNT(*) FROM categories
WHERE categories.clerk_user_id = $1 AND categories.enc_version = 1 AND categories.deleted_at IS NULL)::int AS categories,
(SELECT COUNT(*) FROM items
WHERE items.clerk_user_id = $1 AND items.enc_version = 1 AND items.deleted_at IS NULL)::int AS items,
(SELECT COUNT(*) FROM records
INNER JOIN items ON items.id = records.item_id
WHERE items.clerk_user_id = $1 AND records.enc_version = 1 AND records.deleted_at IS NULL AND items.deleted_at IS NULL)::int AS records;
