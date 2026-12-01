-- name: CreateToken :one
INSERT INTO tokens (
    id,
    scope,
    expiration_date,
    hash,
    user_id
)
VALUES (
    $1, $2, $3, $4, $5
)
RETURNING *;

-- name: DeleteTokenByUserId :exec
DELETE FROM tokens WHERE user_id = $1;

-- name: GetLatestTokenByUserID :one
SELECT *
FROM tokens
WHERE scope = $1 AND user_id = $2
ORDER BY created_at DESC
LIMIT 1;
-- name: IncrementTokenAttempts :one
UPDATE tokens
SET attempts = attempts + 1
WHERE id = $1
RETURNING attempts;
