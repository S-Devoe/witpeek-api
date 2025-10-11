package ws

import (
	"context"
	"encoding/json"
	"log"
	"runtime"
	"time"

	"github.com/oklog/ulid"
	"github.com/redis/go-redis/v9"
)

// DistributedWSManager - Manages WebSocket connections across multiple server instances
type DistributedWSManager struct {
	nodeID      string // Unique identifier for this server instance
	redisClient *redis.Client
	localHub    *ScalableHub
	subscribers map[string]*redis.PubSub // Channel subscriptions
	ctx         context.Context
	cancel      context.CancelFunc
}

// UserPresence tracks online users across all server instances
type UserPresence struct {
	UserID    string    `json:"user_id"`
	NodeID    string    `json:"node_id"` // Which server they're connected to
	LastSeen  time.Time `json:"last_seen"`
	ChatRooms []string  `json:"chat_rooms"` // Rooms they're in
}

// DistributedMessage - Message format for cross-server communication
type DistributedMessage struct {
	Type       string    `json:"type"`      // "user", "room", "broadcast"
	TargetID   string    `json:"target_id"` // UserID for "user", RoomID for "room"
	Message    Message   `json:"message"`
	OriginNode string    `json:"origin_node"`
	Timestamp  time.Time `json:"timestamp"`
}

func NewDistributedWSManager(nodeID string, redisClient *redis.Client, localHub *ScalableHub) *DistributedWSManager {
	ctx, cancel := context.WithCancel(context.Background())

	return &DistributedWSManager{
		nodeID:      nodeID,
		redisClient: redisClient,
		localHub:    localHub,
		subscribers: make(map[string]*redis.PubSub),
		ctx:         ctx,
		cancel:      cancel,
	}
}

func (d *DistributedWSManager) Start() {
	// Subscribe to global message distribution
	d.subscribeToChannel("ws:messages")

	// Subscribe to presence updates
	d.subscribeToChannel("ws:presence")

	// Start heartbeat for this node
	go d.heartbeat()

	// Start cleanup routine for stale presence data
	go d.cleanupStalePresence()
}

func (d *DistributedWSManager) Stop() {
	d.cancel()

	// Clean up subscriptions
	for _, sub := range d.subscribers {
		sub.Close()
	}

	// Remove this node's presence data
	d.removeNodePresence()
}

// SendToUserGlobal - Send message to user across all server instances
func (d *DistributedWSManager) SendToUserGlobal(userID ulid.ULID, message Message) {
	// First try local delivery (fastest)
	d.localHub.SendToUserOptimized(userID, message)

	// Then publish to Redis for other nodes
	distMsg := DistributedMessage{
		Type:       "user",
		TargetID:   userID.String(),
		Message:    message,
		OriginNode: d.nodeID,
		Timestamp:  time.Now(),
	}

	d.publishMessage("ws:messages", distMsg)
}

// SendToRoomGlobal - Send message to room across all server instances
func (d *DistributedWSManager) SendToRoomGlobal(roomID string, message Message) {
	// Local delivery first
	d.localHub.SendToRoomOptimized(roomID, message)

	// Redis distribution
	distMsg := DistributedMessage{
		Type:       "room",
		TargetID:   roomID,
		Message:    message,
		OriginNode: d.nodeID,
		Timestamp:  time.Now(),
	}

	d.publishMessage("ws:messages", distMsg)
}

// UpdateUserPresence - Register user online on this node
func (d *DistributedWSManager) UpdateUserPresence(userID ulid.ULID, chatRooms []string) {
	presence := UserPresence{
		UserID:    userID.String(),
		NodeID:    d.nodeID,
		LastSeen:  time.Now(),
		ChatRooms: chatRooms,
	}

	key := "presence:" + userID.String()
	data, _ := json.Marshal(presence)

	// Set with TTL - auto-expires if not refreshed
	d.redisClient.SetEx(d.ctx, key, data, 30*time.Second)

	// Publish presence update
	d.publishMessage("ws:presence", presence)
}

// RemoveUserPresence - Mark user as offline
func (d *DistributedWSManager) RemoveUserPresence(userID ulid.ULID) {
	key := "presence:" + userID.String()
	d.redisClient.Del(d.ctx, key)

	// Publish offline notification
	presence := UserPresence{
		UserID:   userID.String(),
		NodeID:   d.nodeID,
		LastSeen: time.Now(),
	}
	d.publishMessage("ws:presence", presence)
}

// IsUserOnlineGlobal - Check if user is online on any server instance
func (d *DistributedWSManager) IsUserOnlineGlobal(userID ulid.ULID) (bool, string) {
	key := "presence:" + userID.String()
	data, err := d.redisClient.Get(d.ctx, key).Result()
	if err == redis.Nil {
		return false, ""
	}
	if err != nil {
		log.Printf("Error checking user presence: %v", err)
		return false, ""
	}

	var presence UserPresence
	if err := json.Unmarshal([]byte(data), &presence); err != nil {
		return false, ""
	}

	// Check if presence is recent (within last 30 seconds)
	if time.Since(presence.LastSeen) > 30*time.Second {
		return false, ""
	}

	return true, presence.NodeID
}

// GetOnlineUsersInChat - Get all online users in a specific chat
func (d *DistributedWSManager) GetOnlineUsersInChat(chatID string) []string {
	// Use Redis scan to find all presence keys
	keys, err := d.redisClient.Keys(d.ctx, "presence:*").Result()
	if err != nil {
		log.Printf("Error scanning presence keys: %v", err)
		return nil
	}

	var onlineUsers []string
	for _, key := range keys {
		data, err := d.redisClient.Get(d.ctx, key).Result()
		if err != nil {
			continue
		}

		var presence UserPresence
		if err := json.Unmarshal([]byte(data), &presence); err != nil {
			continue
		}

		// Check if user is in this chat
		for _, room := range presence.ChatRooms {
			if room == chatID {
				onlineUsers = append(onlineUsers, presence.UserID)
				break
			}
		}
	}

	return onlineUsers
}

// subscribeToChannel - Subscribe to Redis pub/sub channel
func (d *DistributedWSManager) subscribeToChannel(channel string) {
	sub := d.redisClient.Subscribe(d.ctx, channel)
	d.subscribers[channel] = sub

	go func() {
		ch := sub.Channel()
		for {
			select {
			case <-d.ctx.Done():
				return
			case msg, ok := <-ch:
				if !ok || msg == nil {
					return
				}
				d.handleRedisMessage(channel, msg.Payload)
			}
		}
	}()
}

// handleRedisMessage - Process messages from other server instances
func (d *DistributedWSManager) handleRedisMessage(channel, payload string) {
	switch channel {
	case "ws:messages":
		var distMsg DistributedMessage
		if err := json.Unmarshal([]byte(payload), &distMsg); err != nil {
			log.Printf("Error parsing distributed message: %v", err)
			return
		}

		// Skip messages from this node (already processed locally)
		if distMsg.OriginNode == d.nodeID {
			return
		}

		// Route message locally
		switch distMsg.Type {
		case "user":
			userID, _ := ulid.Parse(distMsg.TargetID)
			d.localHub.SendToUserOptimized(userID, distMsg.Message)
		case "room":
			d.localHub.SendToRoomOptimized(distMsg.TargetID, distMsg.Message)
		case "broadcast":
			d.localHub.BroadcastToAll(distMsg.Message)
		}

	case "ws:presence":
		// Handle presence updates from other nodes
		var presence UserPresence
		if err := json.Unmarshal([]byte(payload), &presence); err != nil {
			log.Printf("Error parsing presence update: %v", err)
			return
		}

		// Could trigger UI updates for online/offline status
		log.Printf("User %s presence update from node %s", presence.UserID, presence.NodeID)
	}
}

// publishMessage - Publish message to Redis channel
func (d *DistributedWSManager) publishMessage(channel string, data interface{}) {
	payload, err := json.Marshal(data)
	if err != nil {
		log.Printf("Error marshaling message for Redis: %v", err)
		return
	}

	err = d.redisClient.Publish(d.ctx, channel, payload).Err()
	if err != nil {
		log.Printf("Error publishing to Redis channel %s: %v", channel, err)
	}
}

// heartbeat - Periodically update this node's status
func (d *DistributedWSManager) heartbeat() {
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-d.ctx.Done():
			return
		case <-ticker.C:
			// Update node health in Redis
			nodeStatus := map[string]interface{}{
				"node_id":     d.nodeID,
				"last_seen":   time.Now(),
				"connections": d.localHub.GetTotalConnectionCount(),
				"memory_mb":   getMemoryUsage(), // Implement this function
			}

			data, _ := json.Marshal(nodeStatus)
			d.redisClient.SetEx(d.ctx, "node:"+d.nodeID, data, 30*time.Second)
		}
	}
}

// cleanupStalePresence - Remove stale presence data
func (d *DistributedWSManager) cleanupStalePresence() {
	ticker := time.NewTicker(1 * time.Minute)
	defer ticker.Stop()

	for {
		select {
		case <-d.ctx.Done():
			return
		case <-ticker.C:
			// This is handled automatically by Redis TTL, but could add explicit cleanup
		}
	}
}

// removeNodePresence - Clean up when shutting down
func (d *DistributedWSManager) removeNodePresence() {
	d.redisClient.Del(d.ctx, "node:"+d.nodeID)
}

// Helper function - returns current memory usage in MB
func getMemoryUsage() int64 {
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	// Return heap memory in use converted to MB
	return int64(m.HeapInuse / 1024 / 1024)
}

// Message rate limiting per user (prevent spam)
type RateLimiter struct {
	redisClient *redis.Client
	ctx         context.Context
}

func (r *RateLimiter) CheckRateLimit(userID string, action string, limit int, window time.Duration) bool {
	key := "rate:" + action + ":" + userID

	current, err := r.redisClient.Incr(r.ctx, key).Result()
	if err != nil {
		return false // Fail open
	}

	if current == 1 {
		r.redisClient.Expire(r.ctx, key, window)
	}

	return current <= int64(limit)
}
