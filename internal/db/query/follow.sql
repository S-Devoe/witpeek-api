-- name: FollowUser :exec
INSERT INTO follows (follower_id, followed_id)
VALUES ($1, $2)
ON CONFLICT DO NOTHING;

-- name: UnfollowUser :exec
DELETE FROM follows
WHERE follower_id = $1 AND followed_id = $2;
