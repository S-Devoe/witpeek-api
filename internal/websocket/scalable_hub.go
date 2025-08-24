package ws

import (
	"context"
	"log"
	"sync"
	"time"

	"github.com/oklog/ulid"
	"github.com/redis/go-redis/v9"
)

// ScalableHub - Redesigned for high concurrency with minimal mutex contention
type ScalableHub struct {
	// Shard connections across multiple buckets to reduce lock contention
	clientShards []*ClientShard
	shardCount   int

	// Dedicated workers for different operations
	messageWorkers []*MessageWorker
	workerCount    int

	// Buffered channels for async processing
	messageQueue     chan MessageJob
	readReceiptQueue chan ReadReceiptJob

	// Redis client for distributed messaging
	redisClient *redis.Client
	nodeID      string // Unique identifier for this server instance

	// Room membership tracking
	roomMembers map[string]map[ulid.ULID]bool // roomID -> userID -> true
	roomMutex   sync.RWMutex

	// Background workers
	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
}

type ClientShard struct {
	clients       map[*Client]struct{}
	clientsByUser map[ulid.ULID][]*Client // Use slice instead of map for better cache locality
	mu            sync.RWMutex
}

type MessageWorker struct {
	id       int
	jobQueue chan MessageJob
	hub      *ScalableHub
}

type MessageJob struct {
	Type     string
	UserID   ulid.ULID
	Message  Message
	Priority int // High priority for read receipts, normal for chat messages
}

type ReadReceiptJob struct {
	UserID            ulid.ULID
	ChatID            string
	LastReadMessageID string
	Timestamp         time.Time
}

func NewScalableHub(shardCount, workerCount int, redisClient *redis.Client, nodeID string) *ScalableHub {
	if shardCount == 0 {
		shardCount = 32 // Good default for up to 10K users
	}
	if workerCount == 0 {
		workerCount = 8 // Number of CPU cores typically
	}

	ctx, cancel := context.WithCancel(context.Background())

	hub := &ScalableHub{
		clientShards:     make([]*ClientShard, shardCount),
		shardCount:       shardCount,
		messageWorkers:   make([]*MessageWorker, workerCount),
		workerCount:      workerCount,
		messageQueue:     make(chan MessageJob, 10000), // Large buffer for bursts
		readReceiptQueue: make(chan ReadReceiptJob, 5000),
		redisClient:      redisClient,
		nodeID:           nodeID,
		roomMembers:      make(map[string]map[ulid.ULID]bool),
		ctx:              ctx,
		cancel:           cancel,
	}

	// Initialize shards
	for i := 0; i < shardCount; i++ {
		hub.clientShards[i] = &ClientShard{
			clients:       make(map[*Client]struct{}),
			clientsByUser: make(map[ulid.ULID][]*Client),
		}
	}

	// Initialize workers
	for i := 0; i < workerCount; i++ {
		hub.messageWorkers[i] = &MessageWorker{
			id:       i,
			jobQueue: make(chan MessageJob, 1000),
			hub:      hub,
		}
	}

	return hub
}

// Start workers and background processes
func (h *ScalableHub) Start() {
	// Start message workers
	for _, worker := range h.messageWorkers {
		h.wg.Add(1)
		go worker.Start(&h.wg)
	}

	// Start read receipt batch processor
	h.wg.Add(1)
	go h.processReadReceiptBatches()

	// Start message dispatcher
	h.wg.Add(1)
	go h.dispatchMessages()
}

// Stop gracefully shuts down the hub
func (h *ScalableHub) Stop() {
	h.cancel()
	close(h.messageQueue)
	close(h.readReceiptQueue)
	h.wg.Wait()
}

// GetUserShard determines which shard a user belongs to
func (h *ScalableHub) GetUserShard(userID ulid.ULID) int {
	// Use consistent hashing based on user ID
	hash := 0
	for _, b := range userID.String() {
		hash = hash*31 + int(b)
	}
	return (hash & 0x7FFFFFFF) % h.shardCount // Ensure positive
}

// SendToUserOptimized - High-performance user message delivery
func (h *ScalableHub) SendToUserOptimized(userID ulid.ULID, message Message) {
	shardIndex := h.GetUserShard(userID)
	shard := h.clientShards[shardIndex]

	shard.mu.RLock()
	clients := shard.clientsByUser[userID]
	if len(clients) == 0 {
		shard.mu.RUnlock()
		return // User not online
	}

	// Make a copy to avoid holding the lock while sending
	clientsCopy := make([]*Client, len(clients))
	copy(clientsCopy, clients)
	shard.mu.RUnlock()

	// Send to all user's clients without holding lock
	for _, client := range clientsCopy {
		select {
		case client.send <- message:
		default:
			// Client channel full, remove it asynchronously
			h.removeClient(client)
		}
	}
}

// SendToRoomOptimized sends a message to all clients in a room with optimized performance
func (h *ScalableHub) SendToRoomOptimized(roomID string, message Message) {
	// Get room members first
	h.roomMutex.RLock()
	roomUsers, exists := h.roomMembers[roomID]
	if !exists || len(roomUsers) == 0 {
		h.roomMutex.RUnlock()
		return // Room doesn't exist or is empty
	}

	// Copy user IDs to avoid holding room lock while sending
	userIDs := make([]ulid.ULID, 0, len(roomUsers))
	for userID := range roomUsers {
		userIDs = append(userIDs, userID)
	}
	h.roomMutex.RUnlock()

	// Send to each user in the room using the same optimized pattern as SendToUserOptimized
	for _, userID := range userIDs {
		shardIndex := h.GetUserShard(userID)
		shard := h.clientShards[shardIndex]

		shard.mu.RLock()
		clients := shard.clientsByUser[userID]
		if len(clients) == 0 {
			shard.mu.RUnlock()
			continue // User not online
		}

		// Make a copy to avoid holding the lock while sending
		clientsCopy := make([]*Client, len(clients))
		copy(clientsCopy, clients)
		shard.mu.RUnlock()

		// Send to all user's clients without holding lock
		for _, client := range clientsCopy {
			select {
			case client.send <- message:
			default:
				// Client channel full, remove it asynchronously
				h.removeClient(client)
			}
		}
	}

	// TODO: Future Redis implementation for distributed messaging
	// h.publishRoomMessage(roomID, message)
}

// TODO: Legacy room sending methods - commented out for future Redis implementation
/*
// sendToRoomLocal sends message to local clients in a specific room
func (h *ScalableHub) sendToRoomLocal(roomID string, message Message) {
	// Send to all shards in parallel, but only to clients in this room
	var wg sync.WaitGroup
	for _, shard := range h.clientShards {
		wg.Add(1)
		go func(s *ClientShard) {
			defer wg.Done()
			s.mu.RLock()
			defer s.mu.RUnlock()

			for client := range s.clients {
				// Check if client is in this room (you'd need to maintain room membership)
				if h.isClientInRoom(client, roomID) {
					select {
					case client.send <- message:
					default:
						// Client buffer full, skip this client
					}
				}
			}
		}(shard)
	}
	wg.Wait()
}

// publishRoomMessage publishes room message to Redis for distributed delivery
func (h *ScalableHub) publishRoomMessage(roomID string, message Message) {
	if h.redisClient == nil {
		log.Printf("Redis client not available, skipping distributed room message")
		return
	}

	// Create room message with metadata
	roomMessage := map[string]interface{}{
		"roomID":     roomID,
		"message":    message,
		"nodeID":     h.nodeID,
		"timestamp":  time.Now(),
	}

	// Publish to Redis channel for this room
	channel := "ws:room:" + roomID
	if err := h.redisClient.Publish(h.ctx, channel, roomMessage).Err(); err != nil {
		log.Printf("Failed to publish room message to Redis: %v", err)
	}
}
*/

// isClientInRoom checks if a client is subscribed to a specific room
func (h *ScalableHub) isClientInRoom(client *Client, roomID string) bool {
	if client == nil {
		return false
	}

	h.roomMutex.RLock()
	defer h.roomMutex.RUnlock()

	roomUsers, exists := h.roomMembers[roomID]
	if !exists {
		return false
	}

	return roomUsers[client.UserID]
}

// JoinRoom adds a user to a room
func (h *ScalableHub) JoinRoom(userID ulid.ULID, roomID string) {
	h.roomMutex.Lock()
	defer h.roomMutex.Unlock()

	if h.roomMembers[roomID] == nil {
		h.roomMembers[roomID] = make(map[ulid.ULID]bool)
	}
	h.roomMembers[roomID][userID] = true

	log.Printf("User %s joined room %s", userID, roomID)
}

// LeaveRoom removes a user from a room
func (h *ScalableHub) LeaveRoom(userID ulid.ULID, roomID string) {
	h.roomMutex.Lock()
	defer h.roomMutex.Unlock()

	if roomUsers, exists := h.roomMembers[roomID]; exists {
		delete(roomUsers, userID)

		// Clean up empty rooms
		if len(roomUsers) == 0 {
			delete(h.roomMembers, roomID)
		}
	}

	log.Printf("User %s left room %s", userID, roomID)
}

// BroadcastToAll sends a message to all connected clients across all shards
func (h *ScalableHub) BroadcastToAll(message Message) {
	// Send to all shards in parallel
	var wg sync.WaitGroup
	for _, shard := range h.clientShards {
		wg.Add(1)
		go func(s *ClientShard) {
			defer wg.Done()
			s.mu.RLock()
			defer s.mu.RUnlock()

			for client := range s.clients {
				select {
				case client.send <- message:
				default:
					// Client buffer full, skip this client
				}
			}
		}(shard)
	}
	wg.Wait()
}

// GetTotalConnectionCount returns the total number of connected clients across all shards
func (h *ScalableHub) GetTotalConnectionCount() int {
	total := 0
	for _, shard := range h.clientShards {
		shard.mu.RLock()
		total += len(shard.clients)
		shard.mu.RUnlock()
	}
	return total
}

// SendToRoom sends a message to all clients in a specific room (basic implementation)
func (h *ScalableHub) SendToRoom(roomID string, message Message) {
	// Use the same optimized approach as SendToRoomOptimized but without Redis
	h.SendToRoomOptimized(roomID, message)
}

// processReadReceiptBatches - Batch read receipts to reduce DB load
func (h *ScalableHub) processReadReceiptBatches() {
	defer h.wg.Done()

	ticker := time.NewTicker(100 * time.Millisecond) // Process batches every 100ms
	defer ticker.Stop()

	batch := make([]ReadReceiptJob, 0, 100)

	for {
		select {
		case <-h.ctx.Done():
			return
		case job := <-h.readReceiptQueue:
			batch = append(batch, job)
			if len(batch) >= 100 {
				h.processBatch(batch)
				batch = batch[:0] // Reset slice
			}
		case <-ticker.C:
			if len(batch) > 0 {
				h.processBatch(batch)
				batch = batch[:0]
			}
		}
	}
}

// processBatch - Process read receipts in batches for better DB performance
func (h *ScalableHub) processBatch(batch []ReadReceiptJob) {
	// Group by chat_id for more efficient DB operations
	chatGroups := make(map[string][]ReadReceiptJob)
	for _, job := range batch {
		chatGroups[job.ChatID] = append(chatGroups[job.ChatID], job)
	}

	// Process each chat's read receipts
	for chatID, jobs := range chatGroups {
		// For now, process sequentially, but could be parallelized further
		for _, job := range jobs {
			// This would call your existing HandleMarkMessagesAsReadUpTo
			// but could be optimized with batch SQL operations
			log.Printf("Processing read receipt for chat %s, user %s, message %s",
				chatID, job.UserID, job.LastReadMessageID)
		}
	}
}

// AddReadReceiptJob - Queue read receipt for batch processing
func (h *ScalableHub) AddReadReceiptJob(userID ulid.ULID, chatID, lastReadMessageID string) {
	job := ReadReceiptJob{
		UserID:            userID,
		ChatID:            chatID,
		LastReadMessageID: lastReadMessageID,
		Timestamp:         time.Now(),
	}

	select {
	case h.readReceiptQueue <- job:
	default:
		// Queue full, could implement priority dropping or alternative handling
	}
}

// removeClient - Remove a client from its shard
func (h *ScalableHub) removeClient(client *Client) {
	shardIndex := h.GetUserShard(client.UserID)
	shard := h.clientShards[shardIndex]

	shard.mu.Lock()
	defer shard.mu.Unlock()

	delete(shard.clients, client)

	if clients, exists := shard.clientsByUser[client.UserID]; exists {
		// Remove client from slice
		for i, c := range clients {
			if c == client {
				clients[i] = clients[len(clients)-1]
				clients = clients[:len(clients)-1]
				break
			}
		}

		if len(clients) == 0 {
			delete(shard.clientsByUser, client.UserID)
		} else {
			shard.clientsByUser[client.UserID] = clients
		}
	}
}

// MessageWorker processes messages asynchronously
func (w *MessageWorker) Start(wg *sync.WaitGroup) {
	defer wg.Done()

	for job := range w.jobQueue {
		switch job.Type {
		case "send_user":
			w.hub.SendToUserOptimized(job.UserID, job.Message)
		case "send_room":
			// Implement room sending
		}
	}
}

// dispatchMessages - Distribute jobs to workers
func (h *ScalableHub) dispatchMessages() {
	defer h.wg.Done()

	for job := range h.messageQueue {
		// Use round-robin or hash-based distribution
		workerIndex := int(job.UserID.String()[0]) % h.workerCount
		worker := h.messageWorkers[workerIndex]

		select {
		case worker.jobQueue <- job:
		default:
			// Worker busy, could implement backpressure handling
		}
	}
}
