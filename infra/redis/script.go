package redisx

import "github.com/redis/go-redis/v9"

// NOTE: Script keys must include hash tag {postID} so they're cluster-safe.

// LikePostScript atomically handles post likes with metrics and event streaming
var LikePostScript = redis.NewScript(`
-- KEYS: likes_set_key, metrics_hash_key, stream_key
-- ARGV: userID, postID, timestamp
local added = redis.call("SADD", KEYS[1], ARGV[1])
if added == 1 then
  redis.call("HINCRBY", KEYS[2], "likes", 1)
  redis.call("HINCRBY", KEYS[2], "updated_at", ARGV[3])
  redis.call("XADD", KEYS[3], "*", "type","post_reaction", "action", "post_like", "post", ARGV[2], "user", ARGV[1], "delta", "1", "ts", ARGV[3])
  return 1
end
return 0
`)

// UnlikePostScript atomically handles post unlikes
var UnlikePostScript = redis.NewScript(`
-- KEYS: likes_set_key, metrics_hash_key, stream_key
-- ARGV: userID, postID, timestamp
local removed = redis.call("SREM", KEYS[1], ARGV[1])
if removed == 1 then
  redis.call("HINCRBY", KEYS[2], "likes", -1)
  redis.call("HINCRBY", KEYS[2], "updated_at", ARGV[3])
  redis.call("XADD", KEYS[3], "*", "type", "post_reaction", "action", "post_unlike", "post", ARGV[2], "user", ARGV[1], "delta", "-1", "ts", ARGV[3])
  return 1
end
return 0
`)

// ViewPostScript handles view tracking with deduplication
var ViewPostScript = redis.NewScript(`
-- KEYS: viewed_key, views_hll_key, metrics_hash_key, stream_key
-- ARGV: userKey, postID, dedupeTTL, timestamp
local exists = redis.call("EXISTS", KEYS[1])
if exists == 0 then
  redis.call("SET", KEYS[1], 1, "EX", tonumber(ARGV[3]))
  redis.call("PFADD", KEYS[2], ARGV[1])
  redis.call("HINCRBY", KEYS[3], "views", 1)
  redis.call("HSET", KEYS[3], "updated_at", ARGV[4])
  redis.call("XADD", KEYS[4], "*", "type", "post_view", "post", ARGV[2], "user", ARGV[1], "delta", "1", "ts", ARGV[4])
  return 1
end
return 0
`)

// BatchLikeScript processes multiple operations for worker efficiency
var BatchLikeScript = redis.NewScript(`
-- KEYS: stream_key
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
      redis.call("XADD", KEYS[1], "*", "type", "post_like", "post", postID, "user", userID, "delta", "1", "ts", timestamp)
      processed = processed + 1
    end
  elseif action == "unlike" then
    local removed = redis.call("SREM", likes_key, userID)
    if removed == 1 then
      redis.call("HINCRBY", metrics_key, "likes", -1)
      redis.call("HSET", metrics_key, "updated_at", timestamp)
      redis.call("XADD", KEYS[1], "*", "type", "post_unlike", "post", postID, "user", userID, "delta", "-1", "ts", timestamp)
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

// CommentPostScript handles comment creation with metrics
var CommentPostScript = redis.NewScript(`
-- KEYS: comments_list_key, metrics_hash_key, stream_key
-- ARGV: commentID, userID, postID, content, timestamp
redis.call("LPUSH", KEYS[1], ARGV[1])
redis.call("HINCRBY", KEYS[2], "comments", 1)
redis.call("HINCRBY", KEYS[2], "updated_at", ARGV[5])
redis.call("XADD", KEYS[3], "*", "type", "comment_create", "post", ARGV[3], "user", ARGV[2], "comment", ARGV[1], "ts", ARGV[5])
return 1
`)
