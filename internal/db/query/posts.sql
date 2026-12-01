-- name: CreatePost :one
INSERT INTO posts (
  id,
  author_id,
  content,
  media_data,
  location,
  location_code,
  country_code,
  state_code
) VALUES (
  sqlc.arg(id),
  sqlc.arg(author_id),
  sqlc.arg(content),
  sqlc.arg(media_data),
  ST_SetSRID(ST_MakePoint(sqlc.arg(longitude)::float8, sqlc.arg(latitude)::float8), 4326)::geography,
  sqlc.arg(location_code),
  sqlc.arg(country_code),
  sqlc.arg(state_code)
)
RETURNING
  id,
  author_id,
  content,
  media_data,
  location_code,
  country_code,
  state_code,
  created_at;

-- name: CreatePostMetrics :one
INSERT INTO post_metrics_audit (post_id, metric_type, delta)
VALUES ($1, $2, $3)
RETURNING *;

-- name: GetPostByID :one
SELECT
  p.id,
  p.author_id,
  u.name AS author_name,
  u.username AS author_username,
  u.image_url AS author_image_url,
  u.profile_type AS author_profile_type,
  p.content,
  p.media_data,
  p.location_code,
  p.country_code,
  p.state_code,
  COALESCE(ST_Y(p.location::geometry), 0)::float8 AS latitude,
  COALESCE(ST_X(p.location::geometry), 0)::float8 AS longitude,
  p.likes_count,
  p.comments_count,
  p.views_count,
  p.is_pinned,
  p.is_edited,
  p.edited_at,
  p.created_at,
  p.deleted_at,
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
JOIN users u ON p.author_id = u.id
WHERE p.id = $1 AND p.deleted_at IS NULL
LIMIT 1;


-- name: GetPostsByAuthorID :many
SELECT
  p.id,
  p.author_id,
  u.name AS author_name,
  u.username AS author_username,
  u.image_url AS author_image_url,
  u.profile_type AS author_profile_type,
  p.content,
  p.media_data,
  p.location_code,
  p.country_code,
  p.state_code,
  COALESCE(ST_Y(p.location::geometry), 0)::float8 AS latitude,
  COALESCE(ST_X(p.location::geometry), 0)::float8 AS longitude,
  p.likes_count,
  p.comments_count,
  p.views_count,
  p.is_pinned,
  p.is_edited,
  p.edited_at,
  p.created_at,
  p.deleted_at, (
    CASE
      WHEN sqlc.narg(current_user_id)::text IS NULL THEN false
      ELSE EXISTS (
        SELECT 1 FROM post_likes pl
        WHERE pl.post_id = p.id AND pl.user_id = sqlc.arg(current_user_id)
      )
    END
  )::boolean AS is_liked
FROM posts p
JOIN users u ON p.author_id = u.id
WHERE p.author_id = $1 AND p.deleted_at IS NULL
ORDER BY p.created_at DESC
LIMIT $2 OFFSET $3;

-- name: PostsByAuthorIDCount :one
SELECT
  COUNT(*)::int as count
FROM posts
WHERE author_id = $1
  AND deleted_at IS NULL;

-- name: GetLocalPosts :many
SELECT
  p.id,
  p.author_id,
  u.name AS author_name,
  u.username AS author_username,
  u.image_url AS author_image_url,
  u.profile_type AS author_profile_type,
  p.content,
  p.media_data,
  p.location_code,
  p.country_code,
  p.state_code,
  COALESCE(ST_Y(p.location::geometry), 0)::float8 AS latitude,
  COALESCE(ST_X(p.location::geometry), 0)::float8 AS longitude,
  p.likes_count,
  p.comments_count,
  p.views_count,
  p.is_pinned,
  p.is_edited,
  p.edited_at,
  p.created_at,
  p.deleted_at, (
    CASE
      WHEN sqlc.narg(current_user_id)::text IS NULL THEN false
      ELSE EXISTS (
        SELECT 1 FROM post_likes pl
        WHERE pl.post_id = p.id AND pl.user_id = sqlc.arg(current_user_id)
      )
    END
  )::boolean AS is_liked
FROM posts p
JOIN users u ON p.author_id = u.id
WHERE
  p.deleted_at IS NULL
  -- Same state as the viewer (exact ISO 3166-2 match, e.g. US-TX).
  AND p.state_code <> ''
  AND p.state_code = sqlc.arg(state_code)::text
  AND (sqlc.arg(cursor)::text IS NULL OR sqlc.arg(cursor)::text = '' OR p.id < sqlc.arg(cursor))
ORDER BY p.id DESC
LIMIT $1;

-- name: GetNationalPosts :many
SELECT
  p.id,
  p.author_id,
  u.name AS author_name,
  u.username AS author_username,
  u.image_url AS author_image_url,
  u.profile_type AS author_profile_type,
  p.content,
  p.media_data,
  p.location_code,
  p.country_code,
  p.state_code,
  COALESCE(ST_Y(p.location::geometry), 0)::float8 AS latitude,
  COALESCE(ST_X(p.location::geometry), 0)::float8 AS longitude,
  p.likes_count,
  p.comments_count,
  p.views_count,
  p.is_pinned,
  p.is_edited,
  p.edited_at,
  p.created_at,
  p.deleted_at, (
    CASE
      WHEN sqlc.narg(current_user_id)::text IS NULL THEN false
      ELSE EXISTS (
        SELECT 1 FROM post_likes pl
        WHERE pl.post_id = p.id AND pl.user_id = sqlc.arg(current_user_id)
      )
    END
  )::boolean AS is_liked
FROM posts p
JOIN users u ON p.author_id = u.id
WHERE
  p.deleted_at IS NULL
  -- Same country as the viewer, but a different state.
  AND p.country_code <> ''
  AND p.country_code = sqlc.arg(country_code)::text
  AND p.state_code <> sqlc.arg(state_code)::text
  AND (sqlc.arg(cursor)::text IS NULL OR sqlc.arg(cursor)::text = '' OR p.id < sqlc.arg(cursor))
ORDER BY p.id DESC
LIMIT $1;

-- name: GetInternationalPosts :many
SELECT
  p.id,
  p.author_id,
  u.name AS author_name,
  u.username AS author_username,
  u.image_url AS author_image_url,
  u.profile_type AS author_profile_type,
  p.content,
  p.media_data,
  p.location_code,
  p.country_code,
  p.state_code,
  COALESCE(ST_Y(p.location::geometry), 0)::float8 AS latitude,
  COALESCE(ST_X(p.location::geometry), 0)::float8 AS longitude,
  p.likes_count,
  p.comments_count,
  p.views_count,
  p.is_pinned,
  p.is_edited,
  p.edited_at,
  p.created_at,
  p.deleted_at, (
    CASE
      WHEN sqlc.narg(current_user_id)::text IS NULL THEN false
      ELSE EXISTS (
        SELECT 1 FROM post_likes pl
        WHERE pl.post_id = p.id AND pl.user_id = sqlc.arg(current_user_id)
      )
    END
  )::boolean AS is_liked
FROM posts p
JOIN users u ON p.author_id = u.id
WHERE
  p.deleted_at IS NULL
  -- Different country from the viewer.
  AND p.country_code <> ''
  AND p.country_code <> sqlc.arg(country_code)::text
  AND (sqlc.arg(cursor)::text IS NULL OR sqlc.arg(cursor)::text = '' OR p.id < sqlc.arg(cursor))
ORDER BY p.id DESC
LIMIT $1;

-- name: GetPostsForMap :many
-- All non-deleted posts created in the last 24 hours, newest first, for the
-- map view. No geo bucketing and no per-viewer fields (is_liked) so the result
-- is identical for everyone and can be cached under a single global key.
SELECT
  p.id,
  p.author_id,
  u.name AS author_name,
  u.username AS author_username,
  u.image_url AS author_image_url,
  u.profile_type AS author_profile_type,
  p.content,
  p.media_data,
  p.location_code,
  p.country_code,
  p.state_code,
  COALESCE(ST_Y(p.location::geometry), 0)::float8 AS latitude,
  COALESCE(ST_X(p.location::geometry), 0)::float8 AS longitude,
  p.likes_count,
  p.comments_count,
  p.views_count,
  p.is_pinned,
  p.is_edited,
  p.edited_at,
  p.created_at,
  p.deleted_at
FROM posts p
JOIN users u ON p.author_id = u.id
WHERE p.deleted_at IS NULL
  AND p.created_at > now() - interval '24 hours'
ORDER BY p.created_at DESC
LIMIT 500;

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

-- name: CreateCommentIfAbsent :execrows
-- Idempotent insert for the comment worker: a redelivered job finds the row
-- already there and returns 0 instead of failing on the primary key.
INSERT INTO comments (id, post_id, author_id, content, media_data)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (id) DO NOTHING;

-- name: GetCommentsByPostID :many
SELECT c.*,
  u.name AS author_name,
  u.username AS author_username,
  u.image_url AS author_image_url,
  u.profile_type AS author_profile_type,
  EXISTS (
    SELECT 1 FROM comment_likes cl
    WHERE cl.comment_id = c.id AND cl.user_id = sqlc.arg(current_user_id)
  ) AS is_liked
FROM comments c
JOIN users u ON c.author_id = u.id
WHERE c.post_id = sqlc.arg(post_id) AND c.deleted_at IS NULL
  AND (
    (sqlc.arg(cursor_id)::text IS NULL OR sqlc.arg(cursor_id)::text = '' OR c.id < sqlc.arg(cursor_id))
  )
ORDER BY c.created_at ASC
LIMIT $1;

-- name: LockPostLike :exec
-- Serializes like/unlike processing for one (post, user) pair until the
-- transaction ends, so DB and Redis see them in the same order.
SELECT pg_advisory_xact_lock(hashtextextended(sqlc.arg(post_id)::text || ':' || sqlc.arg(user_id)::text, 0));

-- name: LikePost :execrows
INSERT INTO post_likes (post_id, user_id)
VALUES ($1, $2)
ON CONFLICT DO NOTHING;

-- name: UnlikePost :execrows
DELETE FROM post_likes
WHERE post_id = $1 AND user_id = $2;


-- name: LikeComment :execrows
INSERT INTO comment_likes (comment_id, user_id)
VALUES ($1, $2)
ON CONFLICT DO NOTHING;

-- name: UnlikeComment :execrows
DELETE FROM comment_likes
WHERE comment_id = $1 AND user_id = $2;

-- name: AddPostLikeCount :exec
-- Applies a whole batch of likes (+n) or unlikes (-n) in one statement.
UPDATE posts
SET likes_count = GREATEST(likes_count + sqlc.arg(delta)::int, 0)
WHERE id = sqlc.arg(id);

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

-- name: CommentExists :one
SELECT EXISTS(
  SELECT 1 FROM comments 
  WHERE id = $1 AND deleted_at IS NULL
);

-- name: IncrementCommentLikeCount :exec
UPDATE comments
SET likes_count = likes_count + 1
WHERE id = $1;

-- name: DecrementCommentLikeCount :exec
UPDATE comments
SET likes_count = GREATEST(likes_count - 1, 0)
WHERE id = $1;

-- name: EditPost :exec
UPDATE posts
SET content = COALESCE($2, content),
    media_data = COALESCE($3, media_data),
    is_edited = true,
    edited_at = NOW()
WHERE id = $1 AND deleted_at IS NULL;

-- name: DeletePost :execrows
UPDATE posts
SET deleted_at = NOW()
WHERE id = $1 AND deleted_at IS NULL;

-- name: GetPostCounts :one
SELECT
  p.likes_count,
  p.comments_count,
  p.views_count,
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
WHERE p.id = $1 AND p.deleted_at IS NULL
LIMIT 1;