-- Message Management Queries

-- name: CreateMessage :one
INSERT INTO messages (id, chat_id, sender_id, content, message_type, file_data, reply_to_message_id)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING *;

-- name: GetMessageByID :one
SELECT m.*, u.name as sender_name, u.image_url as sender_image_url
FROM messages m
JOIN users u ON m.sender_id = u.id
WHERE m.id = $1;

-- name: GetChatMessages :many
-- Cursor-based pagination for chat messages using ULID (loads older messages when scrolling up)
-- Usage:
--   - Initial load (latest messages): cursor = null or empty string, limit = 20
--   - Load older messages: cursor = oldest_message_id_from_previous_batch, limit = 20
-- Returns messages in DESC order (newest first), so reverse in client if needed
SELECT m.*, u.name as sender_name, u.image_url as sender_image_url
FROM messages m
JOIN users u ON m.sender_id = u.id
WHERE m.chat_id = $1 
AND (sqlc.arg(cursor)::TEXT IS NULL OR sqlc.arg(cursor)::TEXT = '' OR m.id < sqlc.arg(cursor)::TEXT)
ORDER BY m.id DESC
LIMIT $2;

-- name: UpdateMessage :one
UPDATE messages 
SET content = $2, is_edited = TRUE, edited_at = NOW()
WHERE id = $1 AND sender_id = $3
RETURNING *;

-- name: DeleteMessage :exec
DELETE FROM messages 
WHERE id = $1 AND sender_id = $2;

-- name: GetLastMessage :one
SELECT m.*, u.name as sender_name, u.image_url as sender_image_url
FROM messages m
JOIN users u ON m.sender_id = u.id
WHERE m.chat_id = $1
ORDER BY m.created_at DESC
LIMIT 1;

-- name: GetMessagesByType :many
SELECT m.*, u.name as sender_name, u.image_url as sender_image_url
FROM messages m
JOIN users u ON m.sender_id = u.id
WHERE m.chat_id = sqlc.arg(chat_id) AND m.message_type = sqlc.arg(message_type)
AND (sqlc.arg(cursor)::TEXT IS NULL OR sqlc.arg(cursor)::TEXT = '' OR m.id < sqlc.arg(cursor)::TEXT)
ORDER BY m.id DESC
LIMIT $1;

-- name: GetFileMessages :many
-- Get all non-text messages (files, images, videos, audio) with cursor pagination
SELECT m.*, u.name as sender_name, u.image_url as sender_image_url
FROM messages m
JOIN users u ON m.sender_id = u.id
WHERE m.chat_id = sqlc.arg(chat_id)
AND m.message_type != 'text'
AND m.file_data IS NOT NULL
AND (sqlc.arg(cursor)::TEXT IS NULL OR sqlc.arg(cursor)::TEXT = '' OR m.id < sqlc.arg(cursor)::TEXT)
ORDER BY m.id DESC
LIMIT $1;

-- name: SearchMessagesByContent :many
SELECT m.*, u.name as sender_name, u.image_url as sender_image_url, c.type as chat_type, c.name as chat_name
FROM messages m
JOIN users u ON m.sender_id = u.id
JOIN chats c ON m.chat_id = c.id
JOIN chat_participants cp ON c.id = cp.chat_id AND cp.user_id = sqlc.arg(user_id) AND cp.is_active = TRUE
WHERE m.content ILIKE '%' || sqlc.arg(search_term) || '%'
AND (sqlc.arg(cursor)::TEXT IS NULL OR sqlc.arg(cursor)::TEXT = '' OR m.id < sqlc.arg(cursor)::TEXT)
ORDER BY m.id DESC
LIMIT $1;

-- name: SearchFilesByName :many
SELECT m.*, u.name as sender_name, u.image_url as sender_image_url
FROM messages m
JOIN users u ON m.sender_id = u.id
JOIN chat_participants cp ON m.chat_id = cp.chat_id AND cp.user_id = sqlc.arg(user_id) AND cp.is_active = TRUE
WHERE m.file_data IS NOT NULL
AND m.file_data->>'name' ILIKE '%' || sqlc.arg(filename) || '%'
AND (sqlc.arg(cursor)::TEXT IS NULL OR sqlc.arg(cursor)::TEXT = '' OR m.id < sqlc.arg(cursor)::TEXT)
ORDER BY m.id DESC
LIMIT $1;

-- name: GetMessageReplies :many
-- Get all replies to a specific message
SELECT m.*, u.name as sender_name, u.image_url as sender_image_url
FROM messages m
JOIN users u ON m.sender_id = u.id
WHERE m.reply_to_message_id = $1
ORDER BY m.created_at ASC;

-- name: CountChatMessages :one
SELECT COUNT(*) FROM messages WHERE chat_id = $1;

-- name: CountMessagesByType :one
SELECT COUNT(*) FROM messages 
WHERE chat_id = $1 AND message_type = $2;

-- Message Status Queries

-- name: CreateMessageStatus :one
INSERT INTO message_status (message_id, user_id, state)
VALUES ($1, $2, $3)
ON CONFLICT (message_id, user_id) 
DO UPDATE SET state = EXCLUDED.state, at = NOW()
-- Never downgrade (sent < delivered < read): a late "delivered" write must
-- not overwrite a "read" receipt that landed first.
WHERE message_status.state < EXCLUDED.state
RETURNING *;

-- name: GetMessageStatus :many
SELECT ms.*, u.name as user_name
FROM message_status ms
JOIN users u ON ms.user_id = u.id
WHERE ms.message_id = $1
ORDER BY ms.at DESC;

-- name: GetUnreadMessagesCount :one
SELECT COUNT(*)
FROM messages m
LEFT JOIN message_status ms ON m.id = ms.message_id AND ms.user_id = $2 AND ms.state = 'read'
WHERE m.chat_id = $1 
AND m.sender_id != $2
AND ms.message_id IS NULL;

-- name: MarkMessagesAsDelivered :exec
-- Mark messages as delivered for a specific user in a chat
INSERT INTO message_status (message_id, user_id, state)
SELECT m.id, $1, 'delivered'::message_state
FROM messages m
LEFT JOIN message_status ms ON m.id = ms.message_id AND ms.user_id = $1
WHERE m.chat_id = $2
AND m.sender_id != $1
AND (ms.state IS NULL OR ms.state = 'sent')
ON CONFLICT (message_id, user_id) 
DO UPDATE SET 
    state = CASE 
        WHEN message_status.state = 'read' THEN 'read'::message_state
        ELSE 'delivered'::message_state
    END,
    at = NOW();


-- name: MarkMessagesAsReadUpToMessage :exec
-- Mark messages as read for a specific user in a chat up to and including a specific message
INSERT INTO message_status (message_id, user_id, state)
SELECT m.id, $1, 'read'::message_state
FROM messages m
WHERE m.chat_id = $2
AND m.sender_id != $1
AND m.created_at <= (
    SELECT m2.created_at 
    FROM messages m2
    WHERE m2.id = $3 
    AND m2.chat_id = $2
)
AND NOT EXISTS (
    SELECT 1 FROM message_status ms 
    WHERE ms.message_id = m.id 
    AND ms.user_id = $1 
    AND ms.state = 'read'
)
ON CONFLICT (message_id, user_id) 
DO UPDATE SET state = 'read'::message_state, at = NOW();

-- name: MarkSpecificMessageAsRead :one
INSERT INTO message_status (message_id, user_id, state)
VALUES ($1, $2, 'read'::message_state)
ON CONFLICT (message_id, user_id) 
DO UPDATE SET state = 'read'::message_state, at = NOW()
RETURNING *;

-- name: GetUserMessageStatus :one
SELECT state FROM message_status 
WHERE message_id = $1 AND user_id = $2;

-- name: GetMessageDeliveryStatus :many
-- Get delivery status for all participants of a message
SELECT 
    cp.user_id,
    u.name as user_name,
    COALESCE(ms.state, 'sent') as status,
    ms.at as status_at
FROM chat_participants cp
JOIN users u ON cp.user_id = u.id
LEFT JOIN message_status ms ON ms.message_id = $1 AND ms.user_id = cp.user_id
WHERE cp.chat_id = (SELECT chat_id FROM messages WHERE id = $1)
AND cp.is_active = TRUE
AND cp.user_id != (SELECT sender_id FROM messages WHERE id = $1)
ORDER BY ms.at DESC NULLS LAST;

-- Offline Message Delivery Queries

-- name: GetUndeliveredMessages :many
-- Get messages that haven't been delivered to a user yet
SELECT m.*, u.name as sender_name, u.image_url as sender_image_url
FROM messages m
JOIN users u ON m.sender_id = u.id
JOIN chat_participants cp ON m.chat_id = cp.chat_id AND cp.user_id = $1 AND cp.is_active = TRUE
LEFT JOIN message_status ms ON m.id = ms.message_id AND ms.user_id = $1
WHERE m.sender_id != $1 
AND (ms.state IS NULL OR ms.state = 'sent')
ORDER BY m.created_at ASC;

-- name: GetUndeliveredMessagesPage :many
-- One page of a user's undelivered messages, oldest first. Page with after_id
-- (message ids are ULIDs, so they sort by creation time).
SELECT m.*, u.name as sender_name, u.image_url as sender_image_url
FROM messages m
JOIN users u ON m.sender_id = u.id
JOIN chat_participants cp ON m.chat_id = cp.chat_id AND cp.user_id = sqlc.arg(user_id) AND cp.is_active = TRUE
LEFT JOIN message_status ms ON m.id = ms.message_id AND ms.user_id = sqlc.arg(user_id)
WHERE m.sender_id != sqlc.arg(user_id)
  AND (ms.state IS NULL OR ms.state = 'sent')
  AND (sqlc.arg(after_id)::text = '' OR m.id > sqlc.arg(after_id)::text)
ORDER BY m.id ASC
LIMIT sqlc.arg(page_size);

-- name: MarkMessagesDeliveredByIDs :exec
-- Marks exactly the given messages as delivered to the user (never downgrades).
INSERT INTO message_status (message_id, user_id, state)
SELECT unnest(sqlc.arg(message_ids)::text[]), sqlc.arg(user_id), 'delivered'::message_state
ON CONFLICT (message_id, user_id)
DO UPDATE SET state = 'delivered'::message_state, at = NOW()
WHERE message_status.state < 'delivered'::message_state;

-- name: MarkMessagesAsDeliveredForUser :exec
-- Mark all undelivered messages as delivered when user comes online
INSERT INTO message_status (message_id, user_id, state)
SELECT m.id, $1, 'delivered'::message_state
FROM messages m
JOIN chat_participants cp ON m.chat_id = cp.chat_id AND cp.user_id = $1 AND cp.is_active = TRUE
LEFT JOIN message_status ms ON m.id = ms.message_id AND ms.user_id = $1
WHERE m.sender_id != $1 
AND (ms.state IS NULL OR ms.state = 'sent')
ON CONFLICT (message_id, user_id) 
DO UPDATE SET state = 'delivered'::message_state, at = NOW()
WHERE message_status.state < 'delivered'::message_state;

-- name: GetUndeliveredMessagesCount :one
SELECT COUNT(*)
FROM messages m
JOIN chat_participants cp ON m.chat_id = cp.chat_id AND cp.user_id = $1 AND cp.is_active = TRUE
LEFT JOIN message_status ms ON m.id = ms.message_id AND ms.user_id = $1
WHERE m.sender_id != $1 
AND (ms.state IS NULL OR ms.state = 'sent');

-- Advanced Queries

-- name: GetMessagesWithStatus :many
-- Get messages with their status for a specific user
SELECT 
    m.*,
    u.name as sender_name,
    u.image_url as sender_image_url,
    COALESCE(ms.state, 'sent') as message_status,
    ms.at as status_at
FROM messages m
JOIN users u ON m.sender_id = u.id
LEFT JOIN message_status ms ON m.id = ms.message_id AND ms.user_id = $2
WHERE m.chat_id = $1
ORDER BY m.created_at ASC
LIMIT $3 OFFSET $4;

-- name: GetUnreadMessagesByChat :many
-- Get unread messages for a user in specific chat
SELECT m.*, u.name as sender_name, u.image_url as sender_image_url
FROM messages m
JOIN users u ON m.sender_id = u.id
LEFT JOIN message_status ms ON m.id = ms.message_id AND ms.user_id = $2 AND ms.state = 'read'
WHERE m.chat_id = $1 
AND m.sender_id != $2
AND ms.message_id IS NULL
ORDER BY m.created_at ASC;

-- name: GetMessageThread :many
-- Get a message and all its replies
WITH RECURSIVE message_thread AS (
    -- Base case: the original message
    SELECT m.*, u.name as sender_name, u.image_url as sender_image_url, 0 as depth
    FROM messages m
    JOIN users u ON m.sender_id = u.id
    WHERE m.id = $1
    
    UNION ALL
    
    -- Recursive case: replies to messages in the thread
    SELECT m.*, u.name as sender_name, u.image_url as sender_image_url, mt.depth + 1
    FROM messages m
    JOIN users u ON m.sender_id = u.id
    JOIN message_thread mt ON m.reply_to_message_id = mt.id
    WHERE mt.depth < 10 -- Prevent infinite recursion
)
SELECT * FROM message_thread ORDER BY created_at ASC;

-- name: CreateMessageStatuses :exec
-- Bulk form of CreateMessageStatus (same conflict behaviour) for fanning a
-- message out to many recipients in one round trip.
INSERT INTO message_status (message_id, user_id, state)
SELECT
  sqlc.arg(message_id)::text,
  unnest(sqlc.arg(user_ids)::text[]),
  unnest(sqlc.arg(states)::text[])::message_state
ON CONFLICT (message_id, user_id)
DO UPDATE SET state = EXCLUDED.state, at = NOW()
WHERE message_status.state < EXCLUDED.state;
