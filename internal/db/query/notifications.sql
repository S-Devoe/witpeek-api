-- name: RegisterDeviceToken :one
INSERT INTO user_devices (
    id,
    device_id,
    user_id,
    device_token,
    device_type,
    device_name,
    app_version,
    os_version
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
ON CONFLICT (user_id, device_id)
WHERE device_id IS NOT NULL
DO UPDATE SET
    device_token = EXCLUDED.device_token,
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

-- name: DeactivateDeviceTokens :many
-- Batch-deactivates tokens FCM reported as invalid; returns the affected
-- users so their device caches can be invalidated.
UPDATE user_devices
SET is_active = false, updated_at = now()
WHERE device_token = ANY(sqlc.arg(device_tokens)::text[]) AND is_active = true
RETURNING user_id;

-- name: DeactivateUserDeviceToken :execrows
UPDATE user_devices
SET is_active = false, updated_at = now()
WHERE device_token = $1 AND user_id = $2;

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

-- Bulk variants used by SendNotification so a batch of N users costs a
-- constant number of round trips instead of several per user/token.

-- name: CreateNotificationsBulk :exec
INSERT INTO notifications (id, user_id, title, body, data, notification_type, reference_id)
SELECT
  unnest(sqlc.arg(ids)::text[]),
  unnest(sqlc.arg(user_ids)::text[]),
  sqlc.arg(title)::text,
  sqlc.arg(body)::text,
  sqlc.narg(data)::jsonb,
  sqlc.arg(notification_type)::notification_type,
  sqlc.narg(reference_id)::text;

-- name: MarkNotificationsSent :exec
UPDATE notifications
SET sent_at = now()
WHERE id = ANY(sqlc.arg(ids)::text[]);

-- name: CreateDeliveryLogsBulk :exec
INSERT INTO notification_delivery_log (id, notification_id, device_token, fcm_message_id, status, error_message)
SELECT id, notification_id, device_token, NULLIF(fcm_message_id, ''), status, NULLIF(error_message, '')
FROM (
  SELECT
    unnest(sqlc.arg(ids)::text[]) AS id,
    unnest(sqlc.arg(notification_ids)::text[]) AS notification_id,
    unnest(sqlc.arg(device_tokens)::text[]) AS device_token,
    unnest(sqlc.arg(fcm_message_ids)::text[]) AS fcm_message_id,
    unnest(sqlc.arg(statuses)::text[])::notification_delivery_status AS status,
    unnest(sqlc.arg(error_messages)::text[]) AS error_message
) AS t;

-- name: UpdateDevicesLastUsed :exec
UPDATE user_devices
SET last_used_at = now(), updated_at = now()
WHERE device_token = ANY(sqlc.arg(device_tokens)::text[]);
