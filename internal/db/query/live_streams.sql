-- name: CreateLiveStream :one
INSERT INTO live_streams (
    id,
    host_id,
    stream_id,
    room_id,
    status,
    location_code,
    location
) VALUES (
    sqlc.arg(id),
    sqlc.arg(host_id),
    sqlc.arg(stream_id),
    sqlc.arg(room_id),
    sqlc.arg(status),
    sqlc.arg(location_code),
    ST_SetSRID(ST_MakePoint(sqlc.arg(longitude)::float8, sqlc.arg(latitude)::float8), 4326)::geography
)
RETURNING 
    id, 
    host_id, 
    stream_id, 
    room_id, 
    status, 
    location_code,
    ST_Y(location::geometry)::float8 as latitude,
    ST_X(location::geometry)::float8 as longitude,
    viewer_count,
    peak_viewer_count,
    total_views,
    is_public,
    comment_count,
    created_at,
    updated_at,
    deleted_at;

-- name: GetLiveStreamByID :one
SELECT 
    ls.id,
    ls.host_id,
    ls.stream_id,
    ls.room_id,
    ls.status,
    ls.actual_start_time,
    ls.end_time,
    ls.location_code,
    ST_Y(ls.location::geometry)::float8 as latitude,
    ST_X(ls.location::geometry)::float8 as longitude,
    ls.viewer_count,
    ls.peak_viewer_count,
    ls.total_views,
    ls.comment_count,
    ls.created_at,
    ls.updated_at,
    ls.deleted_at,
    u.name as host_name,
    u.username as host_username,
    u.image_url as host_image_url
FROM live_streams ls
JOIN users u ON ls.host_id = u.id
WHERE ls.id = $1 AND ls.deleted_at IS NULL;

-- name: GetLiveStreamByStreamID :one
SELECT 
    ls.id,
    ls.host_id,
    ls.stream_id,
    ls.room_id,
    ls.status,
    ls.actual_start_time,
    ls.end_time,
    ls.location_code,
    ST_Y(ls.location::geometry) as latitude,
    ST_X(ls.location::geometry) as longitude,
    ls.viewer_count,
    ls.peak_viewer_count,
    ls.total_views,
    ls.comment_count,
    ls.created_at,
    ls.updated_at,
    ls.deleted_at,
    u.name as host_name,
    u.username as host_username,
    u.image_url as host_image_url
FROM live_streams ls
JOIN users u ON ls.host_id = u.id
WHERE ls.stream_id = $1 AND ls.deleted_at IS NULL;

-- name: GetActiveLiveStreamByHostID :one
SELECT id,
    host_id,
    stream_id,
    room_id,
    status,
    actual_start_time,
    end_time,
    location_code,
    ST_Y(location::geometry) as latitude,
    ST_X(location::geometry) as longitude,
    viewer_count,
    peak_viewer_count,
    total_views,
    comment_count,
    created_at,
    updated_at,
    deleted_at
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
        WHEN $2 = 'live'::live_stream_status AND actual_start_time IS NULL THEN NOW()
        ELSE actual_start_time
    END,
    end_time = CASE 
        WHEN $2 IN ('ended'::live_stream_status, 'cancelled'::live_stream_status) AND end_time IS NULL THEN NOW()
        ELSE end_time
    END,
    updated_at = NOW()
WHERE id = $1 AND deleted_at IS NULL;

-- name: UpdateLiveStreamMetrics :exec
UPDATE live_streams
SET 
    viewer_count = $2,
    total_views = $3,
    comment_count = $4,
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


-- name: DeleteLiveStream :exec
UPDATE live_streams
SET deleted_at = NOW()
WHERE id = $1 AND deleted_at IS NULL;

-- name: GetLiveStreamsByStatus :many
SELECT 
    ls.id,
    ls.host_id,
    ls.stream_id,
    ls.room_id,
    ls.status,
    ls.actual_start_time,
    ls.end_time,
    ls.location_code,
    ST_Y(ls.location::geometry) as latitude,
    ST_X(ls.location::geometry) as longitude,
    ls.viewer_count,
    ls.peak_viewer_count,
    ls.total_views,
    ls.comment_count,
    ls.created_at,
    ls.updated_at,
    ls.deleted_at,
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
    ls.id,
    ls.host_id,
    ls.stream_id,
    ls.room_id,
    ls.status,
    ls.actual_start_time,
    ls.end_time,
    ls.location_code,
    ST_Y(ls.location::geometry) as latitude,
    ST_X(ls.location::geometry) as longitude,
    ls.viewer_count,
    ls.peak_viewer_count,
    ls.total_views,
    ls.comment_count,
    ls.created_at,
    ls.updated_at,
    ls.deleted_at,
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
    ls.id,
    ls.host_id,
    ls.stream_id,
    ls.room_id,
    ls.status,
    ls.actual_start_time,
    ls.end_time,
    ls.location_code,
    ST_Y(ls.location::geometry) as latitude,
    ST_X(ls.location::geometry) as longitude,
    ls.viewer_count,
    ls.peak_viewer_count,
    ls.total_views,
    ls.comment_count,
    ls.created_at,
    ls.updated_at,
    ls.deleted_at,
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
    ls.id,
    ls.host_id,
    ls.stream_id,
    ls.room_id,
    ls.status,
    ls.actual_start_time,
    ls.end_time,
    ls.location_code,
    ST_Y(ls.location::geometry) as latitude,
    ST_X(ls.location::geometry) as longitude,
    ls.viewer_count,
    ls.peak_viewer_count,
    ls.total_views,
    ls.comment_count,
    ls.created_at,
    ls.updated_at,
    ls.deleted_at,
    u.name as host_name,
    u.username as host_username,
    u.image_url as host_image_url
FROM live_streams ls
JOIN users u ON ls.host_id = u.id
WHERE ls.host_id = $1 
  AND ls.deleted_at IS NULL
ORDER BY ls.created_at DESC
LIMIT $2 OFFSET $3;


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
    ls.host_id as host_id,
    u.name as host_name,
    u.username as host_username
FROM live_stream_viewers lsv
JOIN live_streams ls ON lsv.stream_id = ls.id
JOIN users u ON ls.host_id = u.id
WHERE lsv.user_id = $1
ORDER BY lsv.joined_at DESC
LIMIT $2 OFFSET $3;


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
