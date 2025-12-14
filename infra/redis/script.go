package redisx

import "github.com/redis/go-redis/v9"

// NOTE: Script keys must include hash tag {postID} so they're cluster-safe.
// NOTE: These scripts handle atomic Redis operations for caching/counting ONLY.
//       Event publishing to RabbitMQ is done separately after successful script execution.

// LikePostScript atomically handles post likes with metrics (no stream publishing)
var LikePostScript = redis.NewScript(`
-- KEYS: likes_set_key, metrics_hash_key
-- ARGV: userID, postID, timestamp
local added = redis.call("SADD", KEYS[1], ARGV[1])
if added == 1 then
  redis.call("HINCRBY", KEYS[2], "likes", 1)
  redis.call("HSET", KEYS[2], "updated_at", ARGV[3])
  return 1
end
return 0
`)

// UnlikePostScript atomically handles post unlikes (no stream publishing)
var UnlikePostScript = redis.NewScript(`
-- KEYS: likes_set_key, metrics_hash_key
-- ARGV: userID, postID, timestamp
local removed = redis.call("SREM", KEYS[1], ARGV[1])
if removed == 1 then
  redis.call("HINCRBY", KEYS[2], "likes", -1)
  redis.call("HSET", KEYS[2], "updated_at", ARGV[3])
  return 1
end
return 0
`)

// ViewPostScript handles view tracking with deduplication (no stream publishing)
var ViewPostScript = redis.NewScript(`
-- KEYS: viewed_key, views_hll_key, metrics_hash_key
-- ARGV: userKey, postID, dedupeTTL, timestamp
local exists = redis.call("EXISTS", KEYS[1])
if exists == 0 then
  redis.call("SET", KEYS[1], 1, "EX", tonumber(ARGV[3]))
  redis.call("PFADD", KEYS[2], ARGV[1])
  redis.call("HINCRBY", KEYS[3], "views", 1)
  redis.call("HSET", KEYS[3], "updated_at", ARGV[4])
  return 1
end
return 0
`)

// BatchLikeScript processes multiple operations for worker efficiency (no stream publishing)
var BatchLikeScript = redis.NewScript(`
-- ARGV: [postID1, userID1, action1, postID2, userID2, action2, ..., timestamp]
local processed = 0
local timestamp = ARGV[#ARGV]

for i = 1, (#ARGV - 1), 3 do
  local postID = ARGV[i]
  local userID = ARGV[i + 1]
  local action = ARGV[i + 2]
  
  local likes_key = "post:{" .. postID .. "}:likes"
  local metrics_key = "post:{" .. postID .. "}:metrics"
  
  if action == "like" then
    local added = redis.call("SADD", likes_key, userID)
    if added == 1 then
      redis.call("HINCRBY", metrics_key, "likes", 1)
      redis.call("HSET", metrics_key, "updated_at", timestamp)
      processed = processed + 1
    end
  elseif action == "unlike" then
    local removed = redis.call("SREM", likes_key, userID)
    if removed == 1 then
      redis.call("HINCRBY", metrics_key, "likes", -1)
      redis.call("HSET", metrics_key, "updated_at", timestamp)
      processed = processed + 1
    end
  end
end

return processed
`)

// GetPostMetricsScript efficiently retrieves all metrics
var GetPostMetricsScript = redis.NewScript(`
-- KEYS: likes_set_key, metrics_hash_key, views_hll_key
-- ARGV: (none)
local likes_count = redis.call("SCARD", KEYS[1])
local metrics = redis.call("HMGET", KEYS[2], "views", "comments", "updated_at")
local unique_views = redis.call("PFCOUNT", KEYS[3])

return {
  likes_count,
  metrics[1] or "0",
  unique_views,
  metrics[2] or "0", 
  metrics[3] or "0"
}
`)

// CommentPostScript handles comment creation with metrics (no stream publishing)
var CommentPostScript = redis.NewScript(`
-- KEYS: comment_hash_key, comments_list_key, metrics_hash_key
-- ARGV: commentID, userID, postID, content, timestamp

-- 1. Store the comment data
redis.call("HSET", KEYS[1],
  "id", ARGV[1],
  "user", ARGV[2],
  "post", ARGV[3],
  "content", ARGV[4],
  "created_at", ARGV[5]
)

-- 2. Set TTL for the comment hash (e.g. 1 day)
redis.call("EXPIRE", KEYS[1], 86400)

-- 3. Add comment ID to the post's comments list
redis.call("LPUSH", KEYS[2], ARGV[1])

-- 4. Increment comment count
redis.call("HINCRBY", KEYS[3], "comments", 1)

-- 5. Update post's updated_at timestamp
redis.call("HSET", KEYS[3], "updated_at", ARGV[5])

return 1
`)

// LikeCommentScript handles comment likes (no stream publishing)
var LikeCommentScript = redis.NewScript(`
-- KEYS: comment_likes_set_key, metrics_hash_key
-- ARGV: userID, commentID, timestamp
local added = redis.call("SADD", KEYS[1], ARGV[1])
if added == 1 then
  redis.call("HINCRBY", KEYS[2], "likes", 1)
  redis.call("HSET", KEYS[2], "updated_at", ARGV[3])
  return 1
end
return 0
`)

// UnlikeCommentScript handles comment unlikes (no stream publishing)
var UnlikeCommentScript = redis.NewScript(`
-- KEYS: comment_likes_set_key, metrics_hash_key
-- ARGV: userID, commentID, timestamp
local removed = redis.call("SREM", KEYS[1], ARGV[1])
if removed == 1 then
  redis.call("HINCRBY", KEYS[2], "likes", -1)
  redis.call("HSET", KEYS[2], "updated_at", ARGV[3])
  return 1
end
return 0
`)

// BatchLikeCommentScript processes multiple comment operations (no stream publishing)
var BatchLikeCommentScript = redis.NewScript(`
-- ARGV: [commentID1, userID1, action1, commentID2, userID2, action2, ..., timestamp]
local processed = 0
local timestamp = ARGV[#ARGV]

for i = 1, (#ARGV - 1), 3 do
  local commentID = ARGV[i]
  local userID = ARGV[i + 1]
  local action = ARGV[i + 2]

  local likes_key = "comment:{" .. commentID .. "}:likes"
  local metrics_key = "comment:{" .. commentID .. "}:metrics"
  
  if action == "like" then
    local added = redis.call("SADD", likes_key, userID)
    if added == 1 then
      redis.call("HINCRBY", metrics_key, "likes", 1)
      redis.call("HSET", metrics_key, "updated_at", timestamp)
      processed = processed + 1
    end
  elseif action == "unlike" then
    local removed = redis.call("SREM", likes_key, userID)
    if removed == 1 then
      redis.call("HINCRBY", metrics_key, "likes", -1)
      redis.call("HSET", metrics_key, "updated_at", timestamp)
      processed = processed + 1
    end
  end
end

return processed
`)
