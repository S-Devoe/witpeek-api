-- Chat Management Queries

-- name: CreateChat :one
INSERT INTO chats (id, type, name, description, image_url, created_by)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING *;

-- name: GetChatByID :one
SELECT * FROM chats WHERE id = $1 LIMIT 1;

-- name: UpdateChat :one
UPDATE chats 
SET name = $2, description = $3, image_url = $4
WHERE id = $1
RETURNING *;

-- name: DeleteChat :exec
DELETE FROM chats WHERE id = $1;

-- name: GetChatsByType :many
SELECT * FROM chats 
WHERE type = $1 
ORDER BY updated_at DESC;

-- Personal Chat Queries

-- name: GetPersonalChatBetweenUsers :one
SELECT c.* 
FROM chats c
JOIN chat_participants cp1 ON c.id = cp1.chat_id AND cp1.user_id = $1 AND cp1.is_active = TRUE
JOIN chat_participants cp2 ON c.id = cp2.chat_id AND cp2.user_id = $2 AND cp2.is_active = TRUE
WHERE c.type = 'personal'
LIMIT 1;

-- name: InsertPersonalChatIfAbsent :one
-- Returns the new chat's id, or no row if the pair already has a chat.
INSERT INTO chats (id, type, personal_key)
VALUES ($1, 'personal', sqlc.arg(personal_key)::text)
ON CONFLICT (personal_key) WHERE personal_key IS NOT NULL DO NOTHING
RETURNING id;

-- name: GetPersonalChatIDByKey :one
SELECT id FROM chats WHERE personal_key = sqlc.arg(personal_key)::text;

-- name: CreatePersonalChat :one
-- Create a personal chat (use with AddChatParticipant for both users)
INSERT INTO chats (id, type, created_by)
VALUES ($1, 'personal', $2)
RETURNING *;

-- Chat Participants Management

-- name: AddChatParticipant :one
INSERT INTO chat_participants (chat_id, user_id, role)
VALUES ($1, $2, $3)
RETURNING *;

-- name: GetChatParticipants :many
SELECT cp.*, u.name, u.image_url 
FROM chat_participants cp
JOIN users u ON cp.user_id = u.id
WHERE cp.chat_id = $1 AND cp.is_active = TRUE
ORDER BY cp.joined_at;

-- name: GetActiveParticipantsForChats :many
-- Batched participant lookup for many chats in one query.
SELECT chat_id, user_id FROM chat_participants
WHERE chat_id = ANY(sqlc.arg(chat_ids)::text[]) AND is_active = TRUE;

-- name: GetChatParticipantIDs :many
SELECT user_id FROM chat_participants 
WHERE chat_id = $1 AND is_active = TRUE;

-- name: RemoveChatParticipant :one
UPDATE chat_participants 
SET is_active = FALSE, left_at = NOW()
WHERE chat_id = $1 AND user_id = $2 AND is_active = TRUE
RETURNING *;

-- name: UpdateParticipantRole :one
UPDATE chat_participants 
SET role = $3
WHERE chat_id = $1 AND user_id = $2 AND is_active = TRUE
RETURNING *;

-- name: IsUserInChat :one
SELECT EXISTS(
    SELECT 1 FROM chat_participants 
    WHERE chat_id = $1 AND user_id = $2 AND is_active = TRUE
);

-- name: GetChatPartnerIDs :many
-- Everyone who shares an active chat with the given user (excluding the user).
SELECT DISTINCT other.user_id
FROM chat_participants me
JOIN chat_participants other
  ON other.chat_id = me.chat_id AND other.is_active = TRUE AND other.user_id <> me.user_id
WHERE me.user_id = $1 AND me.is_active = TRUE;

-- name: GetUserActiveChats :many
SELECT DISTINCT c.*
FROM chats c
JOIN chat_participants cp ON c.id = cp.chat_id
WHERE cp.user_id = $1 AND cp.is_active = TRUE
ORDER BY c.updated_at DESC;

-- name: GetChatWithParticipants :one
SELECT 
    c.*,
    ARRAY_AGG(
        JSON_BUILD_OBJECT(
            'user_id', cp.user_id,
            'name', u.name,
            'image_url', u.image_url,
            'role', cp.role,
            'joined_at', cp.joined_at
        ) ORDER BY cp.joined_at
    ) as participants
FROM chats c
JOIN chat_participants cp ON c.id = cp.chat_id AND cp.is_active = TRUE
JOIN users u ON cp.user_id = u.id
WHERE c.id = $1
GROUP BY c.id, c.type, c.name, c.description, c.image_url, c.created_by, c.created_at, c.updated_at;


-- name: GetUserChatsWithLastMessage :many
WITH user_chats AS (
    SELECT DISTINCT c.id as chat_id, c.type, c.name, c.image_url, c.created_at, c.updated_at
    FROM chats c
    JOIN chat_participants cp ON c.id = cp.chat_id
    WHERE cp.user_id = $1 AND cp.is_active = TRUE
),
chat_other_users AS (
    SELECT 
        uc.chat_id,
        uc.type,
        uc.name,
        uc.image_url,
        uc.created_at,
        uc.updated_at,
        CASE 
            WHEN uc.type = 'personal' THEN ou.id
            ELSE NULL
        END as other_user_id,
        CASE 
            WHEN uc.type = 'personal' THEN ou.name::TEXT
            ELSE NULL
        END as other_user_name,
        CASE 
            WHEN uc.type = 'personal' THEN ou.image_url::TEXT
            ELSE NULL
        END as other_user_image_url
    FROM user_chats uc
    LEFT JOIN chat_participants cp ON uc.chat_id = cp.chat_id 
        AND cp.user_id != $1
        AND cp.is_active = TRUE
        AND uc.type = 'personal'
    LEFT JOIN users ou ON cp.user_id = ou.id
),
last_messages AS (
    SELECT DISTINCT ON (m.chat_id)
        m.chat_id,
        m.id as message_id,
        m.content,
        m.message_type,
        m.file_data,
        m.sender_id,
        u.name::TEXT as sender_name,
        u.image_url::TEXT as sender_image_url,
        m.created_at
    FROM messages m
    JOIN users u ON m.sender_id = u.id
    WHERE m.chat_id IN (SELECT chat_id FROM user_chats)
    ORDER BY m.chat_id, m.created_at DESC
),
unread_counts AS (
    SELECT 
        m.chat_id,
        LEAST(COUNT(*), 9)::INTEGER as unread_count
    FROM messages m
    LEFT JOIN message_status ms ON m.id = ms.message_id 
        AND ms.user_id = $1
        AND ms.state = 'read'
    WHERE m.chat_id IN (SELECT chat_id FROM user_chats)
    AND m.sender_id != $1
    AND ms.message_id IS NULL
    GROUP BY m.chat_id
    HAVING COUNT(*) > 0
)
SELECT 
    cou.chat_id,
    cou.type,
    cou.name,
    cou.image_url,
    cou.created_at,
    cou.updated_at,
    cou.other_user_id,
    cou.other_user_name,
    cou.other_user_image_url,
    lm.message_id as last_message_id,
    lm.content as last_message_content,
    lm.message_type as last_message_type,
    lm.file_data as last_message_file_data,
    lm.sender_id as last_message_sender_id,
    lm.sender_name as last_message_sender_name,
    lm.sender_image_url as last_message_sender_image_url,
    lm.created_at as last_message_at,
    COALESCE(uc.unread_count, 0) as unread_count
FROM chat_other_users cou
LEFT JOIN last_messages lm ON cou.chat_id = lm.chat_id
LEFT JOIN unread_counts uc ON cou.chat_id = uc.chat_id
ORDER BY lm.created_at DESC NULLS LAST
LIMIT 50;


-- name: GetRecentChatsForUser :many
SELECT c.*, 
       lm.content as last_message_content,
       lm.message_type as last_message_type,
       lm.created_at as last_message_at,
       lm.sender_id as last_message_sender_id,
       u.name as last_message_sender_name
FROM chats c
JOIN chat_participants cp ON c.id = cp.chat_id AND cp.user_id = $1 AND cp.is_active = TRUE
LEFT JOIN LATERAL (
    SELECT content, message_type, created_at, sender_id
    FROM messages 
    WHERE chat_id = c.id 
    ORDER BY created_at DESC 
    LIMIT 1
) lm ON true
LEFT JOIN users u ON lm.sender_id = u.id
ORDER BY lm.created_at DESC NULLS LAST
LIMIT $2;

-- name: GetChatParticipantsByRole :many
SELECT cp.*, u.name, u.image_url
FROM chat_participants cp
JOIN users u ON cp.user_id = u.id
WHERE cp.chat_id = $1 AND cp.role = $2 AND cp.is_active = TRUE
ORDER BY cp.joined_at;

-- name: CountChatParticipants :one
SELECT COUNT(*) FROM chat_participants 
WHERE chat_id = $1 AND is_active = TRUE;

-- name: GetUserChatHistory :many
SELECT cp.*, c.type, c.name, c.created_at as chat_created_at
FROM chat_participants cp
JOIN chats c ON cp.chat_id = c.id
WHERE cp.user_id = $1
ORDER BY cp.created_at DESC
LIMIT $2 OFFSET $3;
