-- name: FollowUser :execrows
-- Returns 0 when the follow already exists.
INSERT INTO follows (id, follower_id, followed_id)
VALUES ($1, $2, $3)
ON CONFLICT (follower_id, followed_id) DO NOTHING;

-- name: UnfollowUser :exec
DELETE FROM follows
WHERE follower_id = $1 AND followed_id = $2;

-- name: GetFollowerCountByUserID :one
SELECT COUNT(*) as follower_count
FROM follows f
JOIN users u ON f.follower_id = u.id
WHERE f.followed_id = $1 
  AND u.is_suspended = false;


-- name: GetFollowerIDsByUserID :many
SELECT 
  f.follower_id AS user_id,
  f.id AS cursor
FROM follows f
JOIN users u ON f.follower_id = u.id
WHERE f.followed_id = sqlc.arg(followed_id)::text
  AND u.is_suspended = false
  AND (sqlc.arg(cursor)::text IS NULL OR sqlc.arg(cursor)::text = '' OR f.id < sqlc.arg(cursor))
ORDER BY f.id DESC
LIMIT $1;

-- name: GetUserFollowingDetailsByUserID :many
SELECT 
  u.id AS user_id,
  u.username,
  u.name,
  u.image_url,
  u.created_at,
  f.id AS cursor
FROM follows f
JOIN users u ON f.followed_id = u.id
WHERE f.follower_id = sqlc.arg(follower_id)
  AND u.is_suspended = false
  AND (
    NULLIF(sqlc.arg(cursor), '') IS NULL
    OR f.id < sqlc.arg(cursor)
  )
ORDER BY f.id DESC
LIMIT $1;


-- name: GetUserFollowersDetailsByUserID :many
SELECT 
  u.id AS user_id,
  u.username,
  u.name,
  u.image_url,
  u.created_at,
  f.id AS cursor -- this is the follow id, and it is used for pagination here 
FROM follows f
JOIN users u ON f.follower_id = u.id
WHERE f.followed_id = sqlc.arg(followed_id)
  AND u.is_suspended = false
  AND (
    NULLIF(sqlc.arg(cursor), '') IS NULL
    OR f.id < sqlc.arg(cursor)
  )
ORDER BY f.id DESC
LIMIT $1;