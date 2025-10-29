-- name: RegisterDeviceToken :one
INSERT INTO user_devices (id, user_id, device_token, device_type, device_name, app_version, os_version)
VALUES ($1, $2, $3, $4, $5, $6, $7)
ON CONFLICT (device_token) 
DO UPDATE SET 
    user_id = EXCLUDED.user_id,
    device_type = EXCLUDED.device_type,
    device_name = EXCLUDED.device_name,
    app_version = EXCLUDED.app_version,
    os_version = EXCLUDED.os_version,
    is_active = true,
    last_used_at = now(),
    updated_at = now()
RETURNING *;

-- name: UpdateDeviceLastUsed :exec
UPDATE user_devices 
SET last_used_at = now(), updated_at = now()
WHERE device_token = $1;

-- name: DeactivateDevice :exec
UPDATE user_devices 
SET is_active = false, updated_at = now()
WHERE device_token = $1;

-- name: GetActiveDevicesByUserID :many
SELECT * FROM user_devices 
WHERE user_id = $1 AND is_active = true
ORDER BY last_used_at DESC;

-- name: GetActiveDevicesByUserIDs :many
SELECT * FROM user_devices 
WHERE user_id = ANY($1::text[]) AND is_active = true
ORDER BY last_used_at DESC;

-- name: CleanupInactiveDevices :exec
DELETE FROM user_devices 
WHERE last_used_at < $1 AND is_active = false;

-- name: CleanupOldDevices :exec
UPDATE user_devices 
SET is_active = false, updated_at = now()
WHERE last_used_at < $1;

-- name: CreateNotification :one
INSERT INTO notifications (id, user_id, title, body, data, notification_type, reference_id)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING *;

-- name: MarkNotificationSent :exec
UPDATE notifications 
SET sent_at = now()
WHERE id = $1;

-- name: MarkNotificationDelivered :exec
UPDATE notifications 
SET delivered_at = now()
WHERE id = $1;

-- name: MarkNotificationRead :exec
UPDATE notifications 
SET is_read = true, read_at = now()
WHERE id = $1;

-- name: GetUnreadNotifications :many
SELECT * FROM notifications 
WHERE user_id = $1 AND is_read = false
ORDER BY created_at DESC
LIMIT $2 OFFSET $3;

-- name: GetUserNotifications :many
SELECT * FROM notifications 
WHERE user_id = $1
ORDER BY created_at DESC
LIMIT $2 OFFSET $3;

-- name: CreateDeliveryLog :one
INSERT INTO notification_delivery_log (id, notification_id, device_token, fcm_message_id, status, error_message)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING *;

-- name: UpdateDeliveryStatus :exec
UPDATE notification_delivery_log 
SET status = $2, error_message = $3
WHERE id = $1;

-- name: GetDeliveryLogsByNotification :many
SELECT * FROM notification_delivery_log 
WHERE notification_id = $1
ORDER BY created_at DESC;

-- name: GetFailedDeviceTokens :many
SELECT DISTINCT device_token 
FROM notification_delivery_log 
WHERE status = 'invalid_token' 
AND created_at >= $1;

-- name: GetUsersWithinRadius :many
SELECT u.id, u.name, u.username, u.image_url,
       ST_Distance(u.location, ST_SetSRID(ST_MakePoint($2, $3), 4326)) as distance
FROM users u 
WHERE u.location_enabled = true 
  AND u.is_suspended = false
  AND u.id != $1
  AND ST_DWithin(u.location, ST_SetSRID(ST_MakePoint($2, $3), 4326), $4)
ORDER BY distance;

-- name: GetFollowerIDsByUserID :many
SELECT f.follower_id as user_id
FROM follows f
JOIN users u ON f.follower_id = u.id
WHERE f.followed_id = $1 
  AND u.is_suspended = false;

-- name: GetFollowerIDsByUserIDWithLimit :many
SELECT f.follower_id as user_id
FROM follows f
JOIN users u ON f.follower_id = u.id
WHERE f.followed_id = $1 
  AND u.is_suspended = false
LIMIT $2 OFFSET $3;

-- name: GetFollowerCountByUserID :one
SELECT COUNT(*) as follower_count
FROM follows f
JOIN users u ON f.follower_id = u.id
WHERE f.followed_id = $1 
  AND u.is_suspended = false;

-- name: DeactivateUserDevices :exec
UPDATE user_devices 
SET is_active = false, updated_at = now()
WHERE user_id = $1;

-- name: CleanupOldNotifications :exec
DELETE FROM notifications 
WHERE created_at < $1;

-- name: CleanupOldNotificationsBatch :exec
DELETE FROM notifications 
WHERE id IN (
    SELECT id FROM notifications 
    WHERE notifications.created_at < $1 
    LIMIT $2
);

-- name: CountOldNotifications :one
SELECT COUNT(*) 
FROM notifications 
WHERE notifications.created_at < $1;

-- name: CleanupOldDeliveryLogs :exec
DELETE FROM notification_delivery_log 
WHERE created_at < $1;

-- name: CleanupOldDeliveryLogsBatch :exec
DELETE FROM notification_delivery_log 
WHERE id IN (
    SELECT id FROM notification_delivery_log 
    WHERE notification_delivery_log.created_at < $1 
    LIMIT $2
);

-- name: CountOldDeliveryLogs :one
SELECT COUNT(*) 
FROM notification_delivery_log 
WHERE notification_delivery_log.created_at < $1;
