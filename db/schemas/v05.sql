BEGIN;

INSERT INTO categories (name, color, clerk_user_id, enc_version)
SELECT 'Default', '#F4C578', u.clerk_user_id, 1
FROM (
    SELECT DISTINCT i.clerk_user_id
    FROM items i
    JOIN categories c ON c.id = i.category_id
    WHERE i.deleted_at IS NULL AND c.clerk_user_id <> i.clerk_user_id
) u
WHERE NOT EXISTS (
    SELECT 1 FROM categories d
    WHERE d.clerk_user_id = u.clerk_user_id
      AND d.name = 'Default'
      AND d.enc_version = 1
      AND d.deleted_at IS NULL
);

UPDATE items i
SET category_id = (
    SELECT d.id FROM categories d
    WHERE d.clerk_user_id = i.clerk_user_id
      AND d.name = 'Default'
      AND d.enc_version = 1
      AND d.deleted_at IS NULL
    ORDER BY d.id
    LIMIT 1
)
FROM categories c
WHERE c.id = i.category_id
  AND i.deleted_at IS NULL
  AND c.clerk_user_id <> i.clerk_user_id;

COMMIT;
