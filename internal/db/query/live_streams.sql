-- name: CreateLiveStream :one
INSERT INTO live_streams (
    id,
    host_id,
    stream_id,
    room_id,
    title,
    description,
    thumbnail_url,
    status,
    scheduled_start_time,
    location_code,
    location,
    is_public,
    allow_comments,
    allow_screen_share,
    max_viewers,
    is_premium,
    ticket_price
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, 
    ST_SetSRID(ST_MakePoint($11, $12), 4326)::geography,
    $13, $14, $15, $16, $17, $18
)
RETURNING *;

-- name: GetLiveStreamByID :one
SELECT 
    ls.*,
    ST_Y(ls.location::geometry) as latitude,
    ST_X(ls.location::geometry) as longitude,
    u.name as host_name,
    u.username as host_username,
    u.image_url as host_image_url
FROM live_streams ls
JOIN users u ON ls.host_id = u.id
WHERE ls.id = $1 AND ls.deleted_at IS NULL;

-- name: GetLiveStreamByStreamID :one
SELECT 
    ls.*,
    ST_Y(ls.location::geometry) as latitude,
    ST_X(ls.location::geometry) as longitude,
    u.name as host_name,
    u.username as host_username,
    u.image_url as host_image_url
FROM live_streams ls
JOIN users u ON ls.host_id = u.id
WHERE ls.stream_id = $1 AND ls.deleted_at IS NULL;

-- name: GetActiveLiveStreamByHostID :one
SELECT *
FROM live_streams
WHERE host_id = $1 
  AND status IN ('scheduled', 'live')
  AND deleted_at IS NULL
ORDER BY created_at DESC
LIMIT 1;

-- name: UpdateLiveStreamStatus :exec
UPDATE live_streams
SET 
    status = $2,
    actual_start_time = CASE 
        WHEN $2 = 'live' AND actual_start_time IS NULL THEN NOW()
        ELSE actual_start_time
    END,
    end_time = CASE 
        WHEN $2 IN ('ended', 'cancelled') AND end_time IS NULL THEN NOW()
        ELSE end_time
    END,
    updated_at = NOW()
WHERE id = $1 AND deleted_at IS NULL;

-- name: UpdateLiveStreamMetrics :exec
UPDATE live_streams
SET 
    viewer_count = $2,
    total_views = $3,
    like_count = $4,
    comment_count = $5,
    share_count = $6,
    updated_at = NOW()
WHERE id = $1 AND deleted_at IS NULL;

-- name: IncrementLiveStreamViewerCount :exec
UPDATE live_streams
SET viewer_count = viewer_count + 1,
    total_views = total_views + 1
WHERE id = $1 AND deleted_at IS NULL;

-- name: DecrementLiveStreamViewerCount :exec
UPDATE live_streams
SET viewer_count = GREATEST(0, viewer_count - 1)
WHERE id = $1 AND deleted_at IS NULL;

-- name: UpdateLiveStreamDetails :exec
UPDATE live_streams
SET 
    title = COALESCE(sqlc.narg('title'), title),
    description = COALESCE(sqlc.narg('description'), description),
    thumbnail_url = COALESCE(sqlc.narg('thumbnail_url'), thumbnail_url),
    allow_comments = COALESCE(sqlc.narg('allow_comments'), allow_comments),
    allow_screen_share = COALESCE(sqlc.narg('allow_screen_share'), allow_screen_share),
    updated_at = NOW()
WHERE id = $1 AND deleted_at IS NULL;

-- name: DeleteLiveStream :exec
UPDATE live_streams
SET deleted_at = NOW()
WHERE id = $1 AND deleted_at IS NULL;

-- name: GetLiveStreamsByStatus :many
SELECT 
    ls.*,
    ST_Y(ls.location::geometry) as latitude,
    ST_X(ls.location::geometry) as longitude,
    u.name as host_name,
    u.username as host_username,
    u.image_url as host_image_url
FROM live_streams ls
JOIN users u ON ls.host_id = u.id
WHERE ls.status = $1 
  AND ls.deleted_at IS NULL
ORDER BY ls.created_at DESC
LIMIT $2 OFFSET $3;

-- name: GetLiveStreamsByLocationCode :many
SELECT 
    ls.*,
    ST_Y(ls.location::geometry) as latitude,
    ST_X(ls.location::geometry) as longitude,
    u.name as host_name,
    u.username as host_username,
    u.image_url as host_image_url
FROM live_streams ls
JOIN users u ON ls.host_id = u.id
WHERE ls.location_code = $1 
  AND ls.status = 'live'
  AND ls.deleted_at IS NULL
ORDER BY ls.viewer_count DESC, ls.created_at DESC
LIMIT $2 OFFSET $3;

-- name: GetNearbyLiveStreams :many
SELECT 
    ls.*,
    ST_Y(ls.location::geometry) as latitude,
    ST_X(ls.location::geometry) as longitude,
    u.name as host_name,
    u.username as host_username,
    u.image_url as host_image_url,
    ST_Distance(
        ls.location,
        ST_SetSRID(ST_MakePoint(sqlc.arg('longitude'), sqlc.arg('latitude')), 4326)::geography
    ) as distance_meters
FROM live_streams ls
JOIN users u ON ls.host_id = u.id
WHERE ls.status = 'live'
  AND ls.deleted_at IS NULL
  AND ST_DWithin(
      ls.location,
      ST_SetSRID(ST_MakePoint(sqlc.arg('longitude'), sqlc.arg('latitude')), 4326)::geography,
      sqlc.arg('radius_meters')
  )
ORDER BY distance_meters ASC, ls.viewer_count DESC
LIMIT sqlc.arg('limit_count') OFFSET sqlc.arg('offset_count');

-- name: GetUserLiveStreamHistory :many
SELECT 
    ls.*,
    ST_Y(ls.location::geometry) as latitude,
    ST_X(ls.location::geometry) as longitude,
    u.name as host_name,
    u.username as host_username,
    u.image_url as host_image_url
FROM live_streams ls
JOIN users u ON ls.host_id = u.id
WHERE ls.host_id = $1 
  AND ls.deleted_at IS NULL
ORDER BY ls.created_at DESC
LIMIT $2 OFFSET $3;

-- Viewer Management (simplified for analytics)

-- name: UpsertLiveStreamViewer :one
INSERT INTO live_stream_viewers (
    id,
    stream_id,
    user_id
) VALUES (
    $1, $2, $3
)
ON CONFLICT (stream_id, user_id) 
DO UPDATE SET updated_at = NOW()
RETURNING *;

-- name: UpdateViewerWatchDuration :exec
UPDATE live_stream_viewers
SET 
    watch_duration_seconds = $3,
    updated_at = NOW()
WHERE stream_id = $1 AND user_id = $2;

-- name: UpdateViewerEngagement :exec
UPDATE live_stream_viewers
SET 
    has_liked = COALESCE(sqlc.narg('has_liked'), has_liked),
    has_commented = COALESCE(sqlc.narg('has_commented'), has_commented),
    comment_count = COALESCE(sqlc.narg('comment_count'), comment_count),
    updated_at = NOW()
WHERE stream_id = $1 AND user_id = $2;

-- name: GetStreamViewersCount :one
SELECT COUNT(*) as count
FROM live_stream_viewers
WHERE stream_id = $1;

-- name: GetStreamViewers :many
SELECT 
    lsv.*,
    u.name as user_name,
    u.username as username,
    u.image_url as user_image_url
FROM live_stream_viewers lsv
JOIN users u ON lsv.user_id = u.id
WHERE lsv.stream_id = $1 
ORDER BY lsv.joined_at DESC
LIMIT $2 OFFSET $3;

-- name: GetUserViewHistory :many
SELECT 
    lsv.*,
    ls.title as stream_title,
    ls.host_id as host_id,
    u.name as host_name,
    u.username as host_username
FROM live_stream_viewers lsv
JOIN live_streams ls ON lsv.stream_id = ls.id
JOIN users u ON ls.host_id = u.id
WHERE lsv.user_id = $1
ORDER BY lsv.joined_at DESC
LIMIT $2 OFFSET $3;

-- Comments

-- name: AddLiveStreamComment :one
INSERT INTO live_stream_comments (
    id,
    stream_id,
    user_id,
    content
) VALUES (
    $1, $2, $3, $4
)
RETURNING *;

-- name: GetLiveStreamComments :many
SELECT 
    lsc.*,
    u.name as user_name,
    u.username as username,
    u.image_url as user_image_url
FROM live_stream_comments lsc
JOIN users u ON lsc.user_id = u.id
WHERE lsc.stream_id = $1 
  AND lsc.is_deleted = false
ORDER BY lsc.created_at DESC
LIMIT $2 OFFSET $3;

-- name: DeleteLiveStreamComment :exec
UPDATE live_stream_comments
SET is_deleted = true, deleted_at = NOW()
WHERE id = $1;

-- name: PinLiveStreamComment :exec
UPDATE live_stream_comments
SET is_pinned = $2
WHERE id = $1;

-- Likes

-- name: LikeLiveStream :exec
INSERT INTO live_stream_likes (stream_id, user_id)
VALUES ($1, $2)
ON CONFLICT (stream_id, user_id) DO NOTHING;

-- name: UnlikeLiveStream :exec
DELETE FROM live_stream_likes
WHERE stream_id = $1 AND user_id = $2;

-- name: HasUserLikedStream :one
SELECT EXISTS(
    SELECT 1 FROM live_stream_likes
    WHERE stream_id = $1 AND user_id = $2
) as liked;

-- name: GetStreamLikesCount :one
SELECT COUNT(*) as count
FROM live_stream_likes
WHERE stream_id = $1;

-- Notification Queries

-- name: GetFollowerIDsForLiveStreamNotification :many
SELECT follower_id
FROM follows
WHERE followed_id = $1
LIMIT $2 OFFSET $3;

-- name: CountFollowersForLiveStream :one
SELECT COUNT(*) as count
FROM follows
WHERE followed_id = $1;

-- name: GetNearbyUserIDsForLiveStreamNotification :many
SELECT DISTINCT u.id
FROM users u
WHERE u.id != sqlc.arg('host_id')
  AND u.deleted_at IS NULL
  AND u.location IS NOT NULL
  AND ST_DWithin(
      u.location,
      ST_SetSRID(ST_MakePoint(sqlc.arg('longitude'), sqlc.arg('latitude')), 4326)::geography,
      10000  -- 10km radius
  )
LIMIT sqlc.arg('limit_count') OFFSET sqlc.arg('offset_count');

-- name: CountNearbyUsersForLiveStream :one
SELECT COUNT(DISTINCT u.id) as count
FROM users u
WHERE u.id != $1
  AND u.deleted_at IS NULL
  AND u.location IS NOT NULL
  AND ST_DWithin(
      u.location,
      ST_SetSRID(ST_MakePoint($2, $3), 4326)::geography,
      10000  -- 10km radius
  );
