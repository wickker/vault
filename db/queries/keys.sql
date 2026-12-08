-- name: GetUserKeys :one
SELECT *
FROM user_keys
WHERE clerk_user_id = $1;

-- name: CreateUserKeys :one
INSERT INTO user_keys (clerk_user_id, version, kdf_params, kdf_salt, wrapped_key_password, wrapped_key_recovery, verifier_hash)
VALUES ($1, $2, $3, $4, $5, $6, $7)
ON CONFLICT (clerk_user_id) DO NOTHING
RETURNING *;

-- name: UpdatePasswordKey :one
UPDATE user_keys
SET kdf_params = sqlc.arg(kdf_params),
kdf_salt = sqlc.arg(kdf_salt),
wrapped_key_password = sqlc.arg(wrapped_key_password),
verifier_hash = COALESCE(verifier_hash, sqlc.narg(verifier_hash)::bytea)
WHERE clerk_user_id = sqlc.arg(clerk_user_id)
AND (verifier_hash IS NULL OR verifier_hash = sqlc.narg(verifier_hash)::bytea)
RETURNING *;

-- name: SetKeyVerifier :execrows
UPDATE user_keys
SET verifier_hash = $1
WHERE clerk_user_id = $2
AND (verifier_hash IS NULL OR verifier_hash = $1);


-- name: HasUserKeys :one
SELECT EXISTS (
SELECT 1
FROM user_keys
WHERE clerk_user_id = $1
);
