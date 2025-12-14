package ws

import (
	"context"
	"encoding/json"
	"log"
	"runtime"
	"time"

	"github.com/oklog/ulid"
	amqp "github.com/rabbitmq/amqp091-go"
	"github.com/redis/go-redis/v9"
	"github.com/witpeek/infra/rabbitmq"
)

// DistributedWSManager - Manages WebSocket connections across multiple server instances using RabbitMQ
type DistributedWSManager struct {
	nodeID         string        // Unique identifier for this server instance
	redisClient    *redis.Client // Keep Redis for presence tracking (caching)
	rabbitMQClient *rabbitmq.RabbitMQClient
	localHub       *ScalableHub
	ctx            context.Context
	cancel         context.CancelFunc
	msgChannel     <-chan amqp.Delivery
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

func NewDistributedWSManager(nodeID string, redisClient *redis.Client, rabbitMQClient *rabbitmq.RabbitMQClient, localHub *ScalableHub) *DistributedWSManager {
	ctx, cancel := context.WithCancel(context.Background())

	return &DistributedWSManager{
		nodeID:         nodeID,
		redisClient:    redisClient, // Used for presence tracking only
		rabbitMQClient: rabbitMQClient,
		localHub:       localHub,
		ctx:            ctx,
		cancel:         cancel,
	}
}

func (d *DistributedWSManager) Start() {
	if d.rabbitMQClient == nil {
		log.Printf("RabbitMQ client not available, distributed messaging disabled")
		return
	}

	// Setup RabbitMQ exchange and queue for this node
	if err := d.setupRabbitMQ(); err != nil {
		log.Printf("Failed to setup RabbitMQ for distributed messaging: %v", err)
		return
	}

	// Start message consumer
	go d.consumeMessages()

	// Start heartbeat for this node (uses Redis for presence)
	if d.redisClient != nil {
		go d.heartbeat()
		go d.cleanupStalePresence()
	}
}

func (d *DistributedWSManager) setupRabbitMQ() error {
	channel := d.rabbitMQClient.GetChannel()
	if channel == nil {
		return nil
	}

	// Declare fanout exchange for distributed messages
	err := channel.ExchangeDeclare(
		"ws.distributed", // name
		"fanout",         // type
		true,             // durable
		false,            // auto-deleted
		false,            // internal
		false,            // no-wait
		nil,              // arguments
	)
	if err != nil {
		return err
	}

	// Declare unique queue for this node
	queueName := "ws.node." + d.nodeID
	q, err := channel.QueueDeclare(
		queueName, // name
		false,     // durable
		true,      // delete when unused
		true,      // exclusive
		false,     // no-wait
		nil,       // arguments
	)
	if err != nil {
		return err
	}

	// Bind queue to exchange
	err = channel.QueueBind(
		q.Name,           // queue name
		"",               // routing key (ignored for fanout)
		"ws.distributed", // exchange
		false,            // no-wait
		nil,              // arguments
	)
	if err != nil {
		return err
	}

	// Start consuming
	msgs, err := channel.Consume(
		q.Name,                    // queue
		"dist-consumer-"+d.nodeID, // consumer tag
		true,                      // auto-ack
		false,                     // exclusive
		false,                     // no-local
		false,                     // no-wait
		nil,                       // args
	)
	if err != nil {
		return err
	}

	d.msgChannel = msgs
	log.Printf("Distributed WebSocket manager started with RabbitMQ (NodeID: %s)", d.nodeID)
	return nil
}

func (d *DistributedWSManager) consumeMessages() {
	if d.msgChannel == nil {
		return
	}

	for {
		select {
		case <-d.ctx.Done():
			return
		case msg, ok := <-d.msgChannel:
			if !ok {
				return
			}
			d.handleMessage(msg.Body)
		}
	}
}

func (d *DistributedWSManager) handleMessage(payload []byte) {
	var distMsg DistributedMessage
	if err := json.Unmarshal(payload, &distMsg); err != nil {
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
}

func (d *DistributedWSManager) Stop() {
	d.cancel()

	// Remove this node's presence data
	if d.redisClient != nil {
		d.removeNodePresence()
	}
}

// SendToUserGlobal - Send message to user across all server instances
func (d *DistributedWSManager) SendToUserGlobal(userID ulid.ULID, message Message) {
	// First try local delivery (fastest)
	d.localHub.SendToUserOptimized(userID, message)

	// Then publish to RabbitMQ for other nodes
	distMsg := DistributedMessage{
		Type:       "user",
		TargetID:   userID.String(),
		Message:    message,
		OriginNode: d.nodeID,
		Timestamp:  time.Now(),
	}

	d.publishMessage(distMsg)
}

// SendToRoomGlobal - Send message to room across all server instances
func (d *DistributedWSManager) SendToRoomGlobal(roomID string, message Message) {
	// Local delivery first
	d.localHub.SendToRoomOptimized(roomID, message)

	// RabbitMQ distribution
	distMsg := DistributedMessage{
		Type:       "room",
		TargetID:   roomID,
		Message:    message,
		OriginNode: d.nodeID,
		Timestamp:  time.Now(),
	}

	d.publishMessage(distMsg)
}

// UpdateUserPresence - Register user online on this node (uses Redis for storage)
func (d *DistributedWSManager) UpdateUserPresence(userID ulid.ULID, chatRooms []string) {
	if d.redisClient == nil {
		return
	}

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
}

// RemoveUserPresence - Mark user as offline
func (d *DistributedWSManager) RemoveUserPresence(userID ulid.ULID) {
	if d.redisClient == nil {
		return
	}

	key := "presence:" + userID.String()
	d.redisClient.Del(d.ctx, key)
}

// IsUserOnlineGlobal - Check if user is online on any server instance
func (d *DistributedWSManager) IsUserOnlineGlobal(userID ulid.ULID) (bool, string) {
	if d.redisClient == nil {
		return false, ""
	}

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
	if d.redisClient == nil {
		return nil
	}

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

// publishMessage - Publish message to RabbitMQ for distribution
func (d *DistributedWSManager) publishMessage(distMsg DistributedMessage) {
	if d.rabbitMQClient == nil {
		return
	}

	channel := d.rabbitMQClient.GetChannel()
	if channel == nil {
		return
	}

	payload, err := json.Marshal(distMsg)
	if err != nil {
		log.Printf("Error marshaling message for RabbitMQ: %v", err)
		return
	}

	err = channel.PublishWithContext(
		d.ctx,
		"ws.distributed", // exchange
		"",               // routing key (ignored for fanout)
		false,            // mandatory
		false,            // immediate
		amqp.Publishing{
			ContentType: "application/json",
			Body:        payload,
		},
	)
	if err != nil {
		log.Printf("Error publishing to RabbitMQ: %v", err)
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
			if d.redisClient == nil {
				continue
			}
			// Update node health in Redis
			nodeStatus := map[string]interface{}{
				"node_id":     d.nodeID,
				"last_seen":   time.Now(),
				"connections": d.localHub.GetTotalConnectionCount(),
				"memory_mb":   getMemoryUsage(),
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
