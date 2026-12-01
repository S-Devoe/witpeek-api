package ws

import (
	"context"
	"log"
	"strconv"
	"time"

	"github.com/oklog/ulid/v2"
	"github.com/redis/go-redis/v9"
)

// Cluster-wide presence in Redis, so "is this user online / viewing this
// chat?" is answered correctly when the user is connected to another API
// instance. Each connection is a member of a per-user sorted set scored by its
// expiry time (refreshed by a heartbeat, so connections of a crashed node age
// out), and its currently viewed chat is stored in a per-user hash.
const (
	presenceTTL       = 90 * time.Second
	presenceHeartbeat = 30 * time.Second
)

func presenceConnsKey(userID ulid.ULID) string { return "ws:presence:" + userID.String() }
func presenceChatKey(userID ulid.ULID) string  { return "ws:activechat:" + userID.String() }

func presenceCtx() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), 2*time.Second)
}

// publishPresence records (or refreshes) a local connection in Redis.
func (h *ScalableHub) publishPresence(client *Client) {
	if h.redisClient == nil {
		return
	}
	ctx, cancel := presenceCtx()
	defer cancel()
	expires := time.Now().Add(presenceTTL)
	pipe := h.redisClient.Pipeline()
	pipe.ZAdd(ctx, presenceConnsKey(client.UserID), redisZ(float64(expires.Unix()), client.ID.String()))
	pipe.Expire(ctx, presenceConnsKey(client.UserID), presenceTTL)
	if chat := client.ActiveChat(); chat != "" {
		pipe.HSet(ctx, presenceChatKey(client.UserID), client.ID.String(), chat)
	} else {
		pipe.HDel(ctx, presenceChatKey(client.UserID), client.ID.String())
	}
	pipe.Expire(ctx, presenceChatKey(client.UserID), presenceTTL)
	if _, err := pipe.Exec(ctx); err != nil {
		log.Printf("presence: publish for %s failed: %v", client.UserID, err)
	}
}

// clearPresence removes a local connection from Redis.
func (h *ScalableHub) clearPresence(client *Client) {
	if h.redisClient == nil {
		return
	}
	ctx, cancel := presenceCtx()
	defer cancel()
	pipe := h.redisClient.Pipeline()
	pipe.ZRem(ctx, presenceConnsKey(client.UserID), client.ID.String())
	pipe.HDel(ctx, presenceChatKey(client.UserID), client.ID.String())
	if _, err := pipe.Exec(ctx); err != nil {
		log.Printf("presence: clear for %s failed: %v", client.UserID, err)
	}
}

// liveRemoteConnections returns the user's unexpired connection ids from Redis.
func (h *ScalableHub) liveRemoteConnections(userID ulid.ULID) []string {
	if h.redisClient == nil {
		return nil
	}
	ctx, cancel := presenceCtx()
	defer cancel()
	now := time.Now().Unix()
	ids, err := h.redisClient.ZRangeByScore(ctx, presenceConnsKey(userID), redisRangeFrom(now)).Result()
	if err != nil {
		return nil
	}
	return ids
}

// remoteUserViewingChat reports whether any of the user's live connections
// (on any node) is viewing chatID.
func (h *ScalableHub) remoteUserViewingChat(userID ulid.ULID, chatID string) bool {
	ids := h.liveRemoteConnections(userID)
	if len(ids) == 0 {
		return false
	}
	ctx, cancel := presenceCtx()
	defer cancel()
	chats, err := h.redisClient.HMGet(ctx, presenceChatKey(userID), ids...).Result()
	if err != nil {
		return false
	}
	for _, c := range chats {
		if s, ok := c.(string); ok && s == chatID {
			return true
		}
	}
	return false
}

// runPresenceHeartbeat refreshes every local connection's presence entry.
func (h *ScalableHub) runPresenceHeartbeat() {
	defer h.wg.Done()
	if h.redisClient == nil {
		return
	}
	ticker := time.NewTicker(presenceHeartbeat)
	defer ticker.Stop()
	for {
		select {
		case <-h.ctx.Done():
			return
		case <-ticker.C:
			for _, shard := range h.clientShards {
				shard.mu.RLock()
				clients := make([]*Client, 0, len(shard.clients))
				for c := range shard.clients {
					clients = append(clients, c)
				}
				shard.mu.RUnlock()
				for _, c := range clients {
					h.publishPresence(c)
				}
			}
		}
	}
}

func redisZ(score float64, member string) redis.Z { return redis.Z{Score: score, Member: member} }

func redisRangeFrom(min int64) *redis.ZRangeBy {
	return &redis.ZRangeBy{Min: strconv.FormatInt(min, 10), Max: "+inf"}
}
