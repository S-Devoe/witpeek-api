package ws

import (
	"log"
	"os"
	"strconv"

	"github.com/oklog/ulid"
	"github.com/redis/go-redis/v9"
	"github.com/witpeek/infra/rabbitmq"
)

// ScalableWSServerExample shows how to integrate the scalable components
type ScalableWSServerExample struct {
	hub                *ScalableHub
	distributedManager *DistributedWSManager
	nodeID             string
}

// NewScalableWSServer creates a new scalable WebSocket server instance
func NewScalableWSServer(redisClient *redis.Client, rabbitMQClient *rabbitmq.RabbitMQClient) *ScalableWSServerExample {
	// Generate unique node ID (could use hostname + random suffix)
	nodeID := "ws-node-" + generateShortID()

	// Get shard and worker counts from environment or use defaults
	shardCount := getEnvInt("WS_SHARD_COUNT", 32)
	workerCount := getEnvInt("WS_WORKER_COUNT", 8)

	// Create scalable hub
	hub := NewScalableHub(shardCount, workerCount, redisClient, nodeID)

	// Create distributed manager with RabbitMQ
	distributedManager := NewDistributedWSManager(nodeID, redisClient, rabbitMQClient, hub)

	return &ScalableWSServerExample{
		hub:                hub,
		distributedManager: distributedManager,
		nodeID:             nodeID,
	}
}

// Start initializes all components
func (s *ScalableWSServerExample) Start() {
	log.Printf("Starting scalable WebSocket server with node ID: %s", s.nodeID)

	// Start the hub workers
	s.hub.Start()

	// Start distributed manager
	s.distributedManager.Start()

	log.Printf("Scalable WebSocket server started successfully")
}

// Stop gracefully shuts down all components
func (s *ScalableWSServerExample) Stop() {
	log.Printf("Stopping scalable WebSocket server...")

	// Stop distributed manager first
	s.distributedManager.Stop()

	// Stop hub workers
	s.hub.Stop()

	log.Printf("Scalable WebSocket server stopped")
}

// SendMessageToUser sends a message to a user across the distributed system
func (s *ScalableWSServerExample) SendMessageToUser(userID ulid.ULID, message Message) {
	// Use distributed manager for global delivery
	s.distributedManager.SendToUserGlobal(userID, message)
}

// SendMessageToRoom sends a message to a room across the distributed system
func (s *ScalableWSServerExample) SendMessageToRoom(roomID string, message Message) {
	// Use distributed manager for global delivery
	s.distributedManager.SendToRoomGlobal(roomID, message)
}

// RegisterUser registers a user as online on this node
func (s *ScalableWSServerExample) RegisterUser(userID ulid.ULID, chatRooms []string) {
	// Update presence in distributed system
	s.distributedManager.UpdateUserPresence(userID, chatRooms)
}

// UnregisterUser marks a user as offline
func (s *ScalableWSServerExample) UnregisterUser(userID ulid.ULID) {
	// Remove presence from distributed system
	s.distributedManager.RemoveUserPresence(userID)
}

// IsUserOnline checks if a user is online anywhere in the distributed system
func (s *ScalableWSServerExample) IsUserOnline(userID ulid.ULID) (bool, string) {
	return s.distributedManager.IsUserOnlineGlobal(userID)
}

// GetStats returns server statistics
func (s *ScalableWSServerExample) GetStats() map[string]interface{} {
	return map[string]interface{}{
		"node_id":           s.nodeID,
		"total_connections": s.hub.GetTotalConnectionCount(),
		"shard_count":       s.hub.shardCount,
		"worker_count":      s.hub.workerCount,
	}
}

// Helper function to get environment variable as int with default
func getEnvInt(key string, defaultValue int) int {
	if value := os.Getenv(key); value != "" {
		if intValue, err := strconv.Atoi(value); err == nil {
			return intValue
		}
	}
	return defaultValue
}

// generateShortID creates a short unique identifier
func generateShortID() string {
	id, _ := ulid.New(ulid.Now(), nil)
	return id.String()[:8]
}

// Example usage:
/*
func main() {
	// Setup Redis client
	redisClient := redis.NewClient(&redis.Options{
		Addr: "localhost:6379",
	})

	// Create scalable server
	server := NewScalableWSServer(redisClient)

	// Start server
	server.Start()
	defer server.Stop()

	// Example: Send message to user
	userID, _ := ulid.New(ulid.Now(), nil)
	messageID, _ := ulid.New(ulid.Now(), nil)
	fromID, _ := ulid.New(ulid.Now(), nil)
	message := Message{
		ID:      messageID,
		Type:    MessageTypeChat,
		Content: "Hello from scalable server!",
		From:    fromID,
	}

	server.SendMessageToUser(userID, message)

	// Register user as online
	server.RegisterUser(userID, []string{"chat-room-1", "chat-room-2"})

	// Check if user is online
	isOnline, nodeID := server.IsUserOnline(userID)
	log.Printf("User %s online: %v on node: %s", userID, isOnline, nodeID)

	// Get server stats
	stats := server.GetStats()
	log.Printf("Server stats: %+v", stats)
}
*/
