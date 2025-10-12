-- name: CreatePost :one
INSERT INTO posts (
  id,
  author_id,
  content,
  post_type,
  media_data,
  location,
  location_code
) VALUES (
  sqlc.arg(id),
  sqlc.arg(author_id),
  sqlc.arg(content),
  sqlc.arg(post_type),
  sqlc.arg(media_data),
  ST_SetSRID(ST_MakePoint(sqlc.arg(longitude)::float8, sqlc.arg(latitude)::float8), 4326)::geography,
  sqlc.arg(location_code)
)
RETURNING 
  id,
  author_id,
  content,
  post_type,
  media_data,
  location_code,
  created_at;

-- name: CreatePostMetrics :one
INSERT INTO post_metrics_audit (post_id, metric_type, delta)
VALUES ($1, $2, $3)
RETURNING *;

-- name: GetPostByID :one
SELECT
  id,
  author_id,
  content,
  post_type,
  media_data,
  location_code,
  COALESCE(ST_Y(location::geometry), 0)::float8 AS latitude,
  COALESCE(ST_X(location::geometry), 0)::float8 AS longitude,
  likes_count,
  comments_count,
  views_count,
  is_pinned,
  is_edited,
  edited_at,
  created_at,
  deleted_at,
  (
    CASE
      WHEN sqlc.narg(current_user_id)::text IS NULL THEN false
      ELSE EXISTS (
        SELECT 1 FROM post_likes pl
        WHERE pl.post_id = p.id AND pl.user_id = sqlc.arg(current_user_id)
      )
    END
  )::boolean AS is_liked
FROM posts p
WHERE id = $1 AND deleted_at IS NULL
LIMIT 1;

-- name: GetPostsByAuthorID :many
SELECT
  id,
  author_id,
  content,
  post_type,
  media_data,
  location_code,
  COALESCE(ST_Y(location::geometry), 0)::float8 AS latitude,
  COALESCE(ST_X(location::geometry), 0)::float8 AS longitude,
  likes_count,
  comments_count,
  views_count,
  is_pinned,
  is_edited,
  edited_at,
  created_at,
  deleted_at, (
    CASE
      WHEN sqlc.narg(current_user_id)::text IS NULL THEN false
      ELSE EXISTS (
        SELECT 1 FROM post_likes pl
        WHERE pl.post_id = p.id AND pl.user_id = sqlc.arg(current_user_id)
      )
    END
  )::boolean AS is_liked
FROM posts p
WHERE author_id = $1 AND deleted_at IS NULL
ORDER BY created_at DESC
LIMIT $2 OFFSET $3;

-- name: GetAllPosts :many
SELECT
  id,
  author_id,
  content,
  post_type,
  media_data,
  location_code,
  COALESCE(ST_Y(location::geometry), 0)::float8 AS latitude,
  COALESCE(ST_X(location::geometry), 0)::float8 AS longitude,
  likes_count,
  comments_count,
  views_count,
  is_pinned,
  is_edited,
  edited_at,
  created_at,
  deleted_at, (
    CASE
      WHEN sqlc.narg(current_user_id)::text IS NULL THEN false
      ELSE EXISTS (
        SELECT 1 FROM post_likes pl
        WHERE pl.post_id = p.id AND pl.user_id = sqlc.arg(current_user_id)
      )
    END
  )::boolean AS is_liked
FROM posts p
WHERE
  deleted_at IS NULL
  AND (
    (sqlc.narg(post_type)::post_location_type IS NULL OR post_type = sqlc.arg(post_type)::post_location_type)
    AND (sqlc.arg(location_code)::text IS NULL OR sqlc.arg(location_code)::text = '' OR location_code = sqlc.arg(location_code))
    AND (sqlc.arg(cursor)::text IS NULL OR sqlc.arg(cursor)::text = '' OR id < sqlc.arg(cursor))
  )
ORDER BY id DESC
LIMIT $1;

-- name: CreateComment :one
INSERT INTO comments (
  id,
  post_id,
  author_id,
  content,
  media_data
  ) VALUES (
$1, $2, $3, $4, $5
)
RETURNING *;

-- name: GetCommentsByPostID :many
SELECT c.*,
  EXISTS (
    SELECT 1 FROM comment_likes cl
    WHERE cl.comment_id = c.id AND cl.user_id = sqlc.arg(current_user_id)
  ) AS is_liked
FROM comments c
WHERE post_id = sqlc.arg(post_id) AND deleted_at IS NULL
  AND (
    (sqlc.arg(cursor_id)::text IS NULL OR sqlc.arg(cursor_id)::text = '' OR id < sqlc.arg(cursor_id))
  )
ORDER BY created_at ASC
LIMIT $1;

-- name: LikePost :exec
INSERT INTO post_likes (post_id, user_id)
VALUES ($1, $2)
ON CONFLICT DO NOTHING;

-- name: UnlikePost :exec
DELETE FROM post_likes
WHERE post_id = $1 AND user_id = $2;


-- name: LikeComment :exec
INSERT INTO comment_likes (comment_id, user_id)
VALUES ($1, $2)
ON CONFLICT DO NOTHING;

-- name: UnlikeComment :exec
DELETE FROM comment_likes
WHERE comment_id = $1 AND user_id = $2;

-- name: IncrementPostLikeCount :exec
UPDATE posts
SET likes_count = likes_count + 1
WHERE id = $1;

-- name: DecrementPostLikeCount :exec
UPDATE posts
SET likes_count = GREATEST(likes_count - 1, 0)
WHERE id = $1;

-- name: IncrementPostCommentCount :exec
UPDATE posts
SET comments_count = comments_count + 1
WHERE id = $1;

-- name: DecrementPostCommentCount :exec
UPDATE posts
SET comments_count = GREATEST(comments_count - 1, 0)
WHERE id = $1;

-- name: IncrementPostViewCount :exec
UPDATE posts
SET views_count = views_count + 1
WHERE id = $1;

-- name: PostExists :one
SELECT EXISTS(
  SELECT 1 FROM posts 
  WHERE id = $1 AND deleted_at IS NULL
);
