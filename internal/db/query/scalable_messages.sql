-- name: BatchMarkMessagesAsRead :exec
WITH read_updates AS (
  SELECT 
    unnest(sqlc.arg(user_ids)::text[]) as user_id,
    unnest(sqlc.arg(chat_ids)::text[]) as chat_id,  
    unnest(sqlc.arg(last_message_ids)::text[]) as last_message_id,
    unnest(sqlc.arg(read_at_timestamps)::timestamptz[]) as read_at
),
message_cutoffs AS (
  SELECT 
    ru.user_id,
    ru.chat_id,
    ru.read_at,
    m.created_at as cutoff_time
  FROM read_updates ru
  JOIN messages m ON m.id = ru.last_message_id AND m.chat_id = ru.chat_id
  -- Only participants can mark a chat's messages as read.
  JOIN chat_participants cp ON cp.chat_id = ru.chat_id AND cp.user_id = ru.user_id AND cp.is_active = TRUE
)
INSERT INTO message_status (message_id, user_id, state, created_at)
SELECT DISTINCT
  m.id as message_id,
  mc.user_id,
  'read'::message_state,
  mc.read_at
FROM message_cutoffs mc
JOIN messages m ON m.chat_id = mc.chat_id 
  AND m.created_at <= mc.cutoff_time
ON CONFLICT (message_id, user_id) 
DO UPDATE SET 
  state = 'read'::message_state,
  created_at = EXCLUDED.created_at
WHERE message_status.state != 'read';

-- name: BulkCreateMessageStatus :exec
INSERT INTO message_status (message_id, user_id, state, created_at)
SELECT 
  unnest(sqlc.arg(message_ids)::text[]) as message_id,
  unnest(sqlc.arg(user_ids)::text[]) as user_id,
  unnest(sqlc.arg(states)::message_state[]) as state,
  NOW() as created_at
ON CONFLICT (message_id, user_id) 
DO UPDATE SET 
  state = EXCLUDED.state,
  created_at = EXCLUDED.created_at
WHERE message_status.state < EXCLUDED.state;
