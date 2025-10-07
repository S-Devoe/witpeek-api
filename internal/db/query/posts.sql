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
  deleted_at
FROM posts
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
  deleted_at
FROM posts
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
  deleted_at
FROM posts
WHERE
  deleted_at IS NULL
  AND (
    (sqlc.arg(post_type) IS NULL OR post_type = sqlc.arg(post_type))
    OR (sqlc.arg(location_code) IS NULL OR location_code = sqlc.arg(location_code))
    OR (sqlc.arg(cursor_id) IS NULL OR id < sqlc.arg(cursor_id))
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