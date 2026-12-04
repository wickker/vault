-- name: GetUserKeys :one
SELECT *
FROM user_keys
WHERE clerk_user_id = $1;

-- name: CreateUserKeys :one
INSERT INTO user_keys (clerk_user_id, version, kdf_params, kdf_salt, wrapped_key_password, wrapped_key_recovery)
VALUES ($1, $2, $3, $4, $5, $6)
ON CONFLICT (clerk_user_id) DO NOTHING
RETURNING *;

-- name: UpdatePasswordKey :one
UPDATE user_keys
SET kdf_params = $1,
kdf_salt = $2,
wrapped_key_password = $3
WHERE clerk_user_id = $4
RETURNING *;


-- name: HasUserKeys :one
SELECT EXISTS (
SELECT 1
FROM user_keys
WHERE clerk_user_id = $1
);
