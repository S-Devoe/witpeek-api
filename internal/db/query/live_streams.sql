-- name: CreateLiveStream :one
INSERT INTO live_streams (
    id,
    host_id,
    stream_id,
    room_id,
    status,
    location_code,
    location,
    is_public
) VALUES (
    sqlc.arg(id),
    sqlc.arg(host_id),
    sqlc.arg(stream_id),
    sqlc.arg(room_id),
    sqlc.arg(status),
    sqlc.arg(location_code),
    ST_SetSRID(ST_MakePoint(sqlc.arg(longitude)::float8, sqlc.arg(latitude)::float8), 4326)::geography,
    sqlc.arg(is_public)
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
    ls.is_public,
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
    ST_Y(location::geometry)::float8 as latitude,
    ST_X(location::geometry)::float8 as longitude,
    viewer_count,
    peak_viewer_count,
    total_views,
    comment_count,
    is_public,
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

-- name: InsertLiveStreamViewerIfAbsent :one
-- First join: returns the new row id. Returns no row if the user already has
-- a viewer row for this stream (a concurrent or repeated join).
INSERT INTO live_stream_viewers (id, stream_id, user_id)
VALUES ($1, $2, $3)
ON CONFLICT (stream_id, user_id) DO NOTHING
RETURNING id;

-- name: RejoinLiveStreamViewer :one
-- Re-join after leaving. Only matches a viewer who has left, so a repeated
-- join while still watching returns no row and isn't counted twice.
UPDATE live_stream_viewers
SET left_at = NULL, joined_at = NOW(), updated_at = NOW()
WHERE stream_id = $1 AND user_id = $2 AND left_at IS NOT NULL
RETURNING id;

-- name: GetLiveStreamViewerID :one
SELECT id FROM live_stream_viewers
WHERE stream_id = $1 AND user_id = $2;

-- name: IncrementLiveStreamActiveViewers :exec
-- A returning viewer: counts as currently watching but not as a new view.
UPDATE live_streams
SET viewer_count = viewer_count + 1
WHERE id = $1 AND deleted_at IS NULL;

-- name: MarkLiveStreamViewerLeft :execrows
-- Marks a watching viewer as left and accumulates watch time. Matches by user
-- id (leave endpoint) or viewer row id (the id GetStream knows the viewer by,
-- used by the viewer-left webhook). Returns 0 if they already left, so the
-- endpoint and the webhook can't both decrement the viewer count.
UPDATE live_stream_viewers
SET left_at = NOW(),
    updated_at = NOW(),
    watch_duration_seconds = COALESCE(watch_duration_seconds, 0)
        + GREATEST(0, EXTRACT(EPOCH FROM (NOW() - joined_at)))::int
WHERE stream_id = sqlc.arg(stream_id)
  AND (user_id = sqlc.arg(viewer) OR id = sqlc.arg(viewer))
  AND left_at IS NULL;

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

-- name: GetActiveLiveUsers :many
-- Public alerts only. The result is identical for every viewer, so it is
-- cached under one global key. Private alerts are fetched per viewer with
-- GetPrivateLiveUsersForViewer.
SELECT
    ls.id,
    ls.host_id,
    ls.stream_id,
    ls.location_code,
    ST_Y(ls.location::geometry)::float8 AS latitude,
    ST_X(ls.location::geometry)::float8 AS longitude,
    ls.viewer_count,
    ls.created_at,
    u.name AS host_name,
    u.username AS host_username,
    u.image_url AS host_image_url
FROM live_streams ls
JOIN users u ON ls.host_id = u.id
WHERE ls.status = 'live'
  AND ls.deleted_at IS NULL
  AND ls.is_public = true
  AND u.deleted_at IS NULL
  AND (sqlc.arg(cursor)::text IS NULL OR sqlc.arg(cursor)::text = '' OR ls.id < sqlc.arg(cursor))
ORDER BY ls.viewer_count DESC, ls.created_at DESC
LIMIT $1;

-- name: GetPrivateLiveUsersForViewer :many
-- Private alerts the viewer is allowed to see: their own, and those of hosts
-- who have added the viewer as a trusted contact.
SELECT
    ls.id,
    ls.host_id,
    ls.stream_id,
    ls.location_code,
    ST_Y(ls.location::geometry)::float8 AS latitude,
    ST_X(ls.location::geometry)::float8 AS longitude,
    ls.viewer_count,
    ls.created_at,
    u.name AS host_name,
    u.username AS host_username,
    u.image_url AS host_image_url
FROM live_streams ls
JOIN users u ON ls.host_id = u.id
WHERE ls.status = 'live'
  AND ls.deleted_at IS NULL
  AND ls.is_public = false
  AND u.deleted_at IS NULL
  AND (
      ls.host_id = sqlc.arg(viewer_id)
      OR EXISTS (
          SELECT 1 FROM trusted_contacts tc
          WHERE tc.user_id = ls.host_id
            AND tc.contact_id = sqlc.arg(viewer_id)
      )
  )
ORDER BY ls.created_at DESC
LIMIT 200;

-- name: GetHostsTrustingViewer :many
-- Of the given host IDs, returns those who have the viewer as a trusted contact.
SELECT tc.user_id
FROM trusted_contacts tc
WHERE tc.contact_id = sqlc.arg(viewer_id)
  AND tc.user_id = ANY(sqlc.arg(host_ids)::text[]);
