package ws

import (
	"context"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/oklog/ulid"
	"github.com/redis/go-redis/v9"
	db "github.com/witpeek/internal/db/sqlc"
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
	rooms       map[string]*Room              // Full room data
	roomMutex   sync.RWMutex

	// Background workers
	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup

	// WebSocket server reference for offline message handling
	wsServer *WSServer

	// Register and unregister channels for compatibility
	register   chan *Client
	unregister chan *Client

	// Connection and performance management
	connectionManager *ConnectionManager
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
	Priority int     // High priority for read receipts, normal for chat messages
	Client   *Client // Include client for message processing
}

type ReadReceiptJob struct {
	UserID            ulid.ULID
	ChatID            string
	LastReadMessageID string
	Timestamp         time.Time
}

func NewScalableHub(shardCount, workerCount int, redisClient *redis.Client, nodeID string) *ScalableHub {
	if shardCount == 0 {
		shardCount = 64 // Optimized for 100K users
	}
	if workerCount == 0 {
		workerCount = 16 // Increase default worker count
	}

	ctx, cancel := context.WithCancel(context.Background())

	// Initialize connection manager with optimized limits
	connectionManager := NewConnectionManager(DefaultConnectionLimits())

	hub := &ScalableHub{
		clientShards:      make([]*ClientShard, shardCount),
		shardCount:        shardCount,
		messageWorkers:    make([]*MessageWorker, workerCount),
		workerCount:       workerCount,
		messageQueue:      make(chan MessageJob, 20000),     // Increased buffer for 100K users
		readReceiptQueue:  make(chan ReadReceiptJob, 10000), // Increased buffer
		redisClient:       redisClient,
		nodeID:            nodeID,
		roomMembers:       make(map[string]map[ulid.ULID]bool),
		rooms:             make(map[string]*Room),
		ctx:               ctx,
		cancel:            cancel,
		connectionManager: connectionManager,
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
	log.Printf("ScalableHub: Starting shutdown...")

	// First, cancel the context to signal all goroutines to stop
	h.cancel()
	log.Printf("ScalableHub: Context cancelled")

	// Give goroutines a moment to see the cancellation and exit gracefully
	time.Sleep(500 * time.Millisecond)

	// Then close channels to unblock any remaining channel operations
	// Close in specific order to avoid deadlocks
	select {
	case <-time.After(100 * time.Millisecond):
		// Close main queues first
		close(h.messageQueue)
		close(h.readReceiptQueue)
		log.Printf("ScalableHub: Main queues closed")
	default:
	}

	// Close all worker job queues after a brief delay
	time.Sleep(100 * time.Millisecond)
	for i, worker := range h.messageWorkers {
		if worker != nil {
			close(worker.jobQueue)
			log.Printf("ScalableHub: Worker %d job queue closed", i)
		}
	}

	// Clean up connection manager
	if h.connectionManager != nil {
		h.connectionManager.Stop()
		log.Printf("ScalableHub: Connection manager stopped")
	}

	// Wait for goroutines with a timeout
	done := make(chan struct{})
	go func() {
		h.wg.Wait()
		close(done)
	}()

	select {
	case <-done:
		log.Printf("ScalableHub: All goroutines stopped gracefully")
	case <-time.After(3 * time.Second):
		log.Printf("ScalableHub: Timeout waiting for goroutines to stop, proceeding anyway")
	}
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

// SendToUser sends a message to a specific user (all their connected clients)
func (h *ScalableHub) SendToUser(userID ulid.ULID, message Message) {
	h.SendToUserOptimized(userID, message)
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

// JoinRoom adds a user to a room
func (h *ScalableHub) JoinRoom(roomID string, userID ulid.ULID) error {
	h.roomMutex.Lock()
	defer h.roomMutex.Unlock()

	// Check if room exists
	if _, exists := h.rooms[roomID]; !exists {
		return fmt.Errorf("room %s does not exist", roomID)
	}

	if h.roomMembers[roomID] == nil {
		h.roomMembers[roomID] = make(map[ulid.ULID]bool)
	}
	h.roomMembers[roomID][userID] = true

	// Update room object if it exists
	if room, exists := h.rooms[roomID]; exists {
		room.Members[userID] = struct{}{}
		room.UpdatedAt = time.Now()
	}

	log.Printf("User %s joined room %s", userID, roomID)
	return nil
}

// LeaveRoom removes a user from a room
func (h *ScalableHub) LeaveRoom(roomID string, userID ulid.ULID) error {
	h.roomMutex.Lock()
	defer h.roomMutex.Unlock()

	// Check if room exists
	if _, exists := h.rooms[roomID]; !exists {
		return fmt.Errorf("room %s does not exist", roomID)
	}

	if roomUsers, exists := h.roomMembers[roomID]; exists {
		delete(roomUsers, userID)

		// Clean up empty rooms
		if len(roomUsers) == 0 {
			delete(h.roomMembers, roomID)
		}
	}

	// Update room object if it exists
	if room, exists := h.rooms[roomID]; exists {
		delete(room.Members, userID)
		room.UpdatedAt = time.Now()
	}

	log.Printf("User %s left room %s", userID, roomID)
	return nil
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
	log.Printf("ScalableHub: Read receipt batch processor starting")

	ticker := time.NewTicker(100 * time.Millisecond) // Process batches every 100ms
	defer ticker.Stop()

	batch := make([]ReadReceiptJob, 0, 100)

	for {
		select {
		case <-h.ctx.Done():
			// Process any remaining items before stopping
			log.Printf("ScalableHub: Read receipt processor context cancelled, processing final batch")
			if len(batch) > 0 {
				h.processBatch(batch)
			}
			log.Printf("ScalableHub: Read receipt processor stopping")
			return
		case job, ok := <-h.readReceiptQueue:
			if !ok {
				// Channel closed, process remaining and exit
				log.Printf("ScalableHub: Read receipt queue closed, processing final batch")
				if len(batch) > 0 {
					h.processBatch(batch)
				}
				log.Printf("ScalableHub: Read receipt processor stopping")
				return
			}

			// Check context again before processing
			select {
			case <-h.ctx.Done():
				log.Printf("ScalableHub: Read receipt processor context cancelled during job processing")
				if len(batch) > 0 {
					h.processBatch(batch)
				}
				return
			default:
			}

			batch = append(batch, job)
			if len(batch) >= 100 {
				h.processBatch(batch)
				batch = batch[:0] // Reset slice
			}
		case <-ticker.C:
			// Check context before processing batch
			select {
			case <-h.ctx.Done():
				log.Printf("ScalableHub: Read receipt processor context cancelled during ticker")
				if len(batch) > 0 {
					h.processBatch(batch)
				}
				return
			default:
			}

			if len(batch) > 0 {
				h.processBatch(batch)
				batch = batch[:0]
			}
		}
	}
}

// processBatch - Process read receipts in batches for better DB performance
func (h *ScalableHub) processBatch(batch []ReadReceiptJob) {
	if len(batch) == 0 {
		return
	}

	// Use direct database batch processing instead of going through BatchedReadReceiptProcessor
	// to avoid double-batching and potential bottlenecks
	if h.wsServer != nil && h.wsServer.Deps != nil && h.wsServer.Deps.Store != nil {
		// Prepare batch parameters for direct database call
		userIDs := make([]string, len(batch))
		chatIDs := make([]string, len(batch))
		messageIDs := make([]string, len(batch))
		timestamps := make([]time.Time, len(batch))

		for i, job := range batch {
			userIDs[i] = job.UserID.String()
			chatIDs[i] = job.ChatID
			messageIDs[i] = job.LastReadMessageID
			timestamps[i] = job.Timestamp
		}

		// Direct database batch call - more efficient than going through BatchedReadReceiptProcessor
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		err := h.wsServer.Deps.Store.BatchMarkMessagesAsRead(ctx, db.BatchMarkMessagesAsReadParams{
			UserIds:          userIDs,
			ChatIds:          chatIDs,
			LastMessageIds:   messageIDs,
			ReadAtTimestamps: timestamps,
		})

		if err != nil {
			log.Printf("ScalableHub: Failed to process read receipt batch of %d items: %v", len(batch), err)
		} else {
			// log.Printf("ScalableHub: Successfully processed read receipt batch of %d items", len(batch))

			// Notify other participants about read status changes
			h.notifyBatchReadStatusUpdates(batch)
		}
	} else {
		log.Printf("ScalableHub: WSServer or dependencies not available for batch processing")
	}
}

// notifyBatchReadStatusUpdates notifies other chat participants about batch read status changes
func (h *ScalableHub) notifyBatchReadStatusUpdates(batch []ReadReceiptJob) {
	// Group notifications by chat to avoid spam
	chatNotifications := make(map[string]ulid.ULID) // chatID -> userID who read

	for _, job := range batch {
		chatNotifications[job.ChatID] = job.UserID
	}

	// Send notifications for each chat
	for chatID, userID := range chatNotifications {
		if h.wsServer != nil {
			go h.wsServer.notifyMessageStatusUpdate(userID, chatID, "read")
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

	// Remove the connection from manager
	h.connectionManager.RemoveConnection(client.UserID)

	// totalConnections, _ := h.connectionManager.GetConnectionStats()
	// log.Printf("Client removed for user %s. Total connections: %d",
	// 	client.UserID, totalConnections)
}

// MessageWorker processes messages asynchronously
func (w *MessageWorker) Start(wg *sync.WaitGroup) {
	defer wg.Done()
	log.Printf("MessageWorker %d: Starting", w.id)

	for {
		select {
		case <-w.hub.ctx.Done():
			// Context cancelled, worker should stop immediately
			log.Printf("MessageWorker %d: Context cancelled, stopping", w.id)
			return
		case job, ok := <-w.jobQueue:
			if !ok {
				// Channel closed, worker should stop
				log.Printf("MessageWorker %d: Job queue closed, stopping", w.id)
				return
			}

			// Check context again before processing
			select {
			case <-w.hub.ctx.Done():
				log.Printf("MessageWorker %d: Context cancelled during job processing, stopping", w.id)
				return
			default:
			}

			switch job.Type {
			case "handle_message":
				w.hub.processMessage(job.Message, job.Client)
			case "send_user":
				w.hub.SendToUserOptimized(job.UserID, job.Message)
			case "send_room":
				// Implement room sending
			default:
				log.Printf("Unknown job type: %s", job.Type)
			}
		}
	}
}

// dispatchMessages - Distribute jobs to workers
func (h *ScalableHub) dispatchMessages() {
	defer h.wg.Done()
	log.Printf("ScalableHub: Message dispatcher starting")

	for {
		select {
		case <-h.ctx.Done():
			log.Printf("ScalableHub: Message dispatcher context cancelled, stopping")
			return
		case job, ok := <-h.messageQueue:
			if !ok {
				// Channel closed
				log.Printf("ScalableHub: Message queue closed, dispatcher stopping")
				return
			}

			// Check context again before processing
			select {
			case <-h.ctx.Done():
				log.Printf("ScalableHub: Message dispatcher context cancelled during job processing, stopping")
				return
			default:
			}

			// Use round-robin or hash-based distribution
			workerIndex := int(job.UserID.String()[0]) % h.workerCount
			worker := h.messageWorkers[workerIndex]

			select {
			case worker.jobQueue <- job:
				// Job sent successfully
			case <-h.ctx.Done():
				log.Printf("ScalableHub: Message dispatcher context cancelled while sending to worker, stopping")
				return
			default:
				// Worker busy, could implement backpressure handling
				log.Printf("ScalableHub: Worker %d busy, dropping job", workerIndex)
			}
		}
	}
}

// SetWSServer sets the WebSocket server reference for offline message handling
func (h *ScalableHub) SetWSServer(server *WSServer) {
	h.wsServer = server
}

// RegisterClient adds a client to the appropriate shard
func (h *ScalableHub) RegisterClient(client *Client) {
	// Check connection limits
	if !h.connectionManager.CanAcceptConnection(client.UserID) {
		log.Printf("Connection rejected for user %s due to limits", client.UserID)
		client.conn.Close()
		return
	}

	shardIndex := h.GetUserShard(client.UserID)
	shard := h.clientShards[shardIndex]

	shard.mu.Lock()
	defer shard.mu.Unlock()

	shard.clients[client] = struct{}{}
	shard.clientsByUser[client.UserID] = append(shard.clientsByUser[client.UserID], client)

	// Record the connection
	h.connectionManager.AddConnection(client.UserID)

	// totalConnections, _ := h.connectionManager.GetConnectionStats()
	// log.Printf("Client registered for user %s. Total connections: %d",
	// 	client.UserID, totalConnections)
} // UnregisterClient removes a client from its shard
func (h *ScalableHub) UnregisterClient(client *Client) {
	h.removeClient(client)
}

// HandleMessage routes messages based on chat type and saves to database
func (h *ScalableHub) HandleMessage(message Message, sender *Client) {
	if h.wsServer == nil {
		return // No WSServer reference, can't save to database
	}

	// Add message to processing queue for async handling
	job := MessageJob{
		Type:     "handle_message",
		UserID:   sender.UserID,
		Message:  message,
		Priority: 1, // Normal priority
		Client:   sender,
	}

	select {
	case h.messageQueue <- job:
	default:
		// Queue full, process synchronously as fallback
		h.processMessage(message, sender)
	}
}

// processMessage handles message processing logic
func (h *ScalableHub) processMessage(message Message, sender *Client) {
	switch message.Type {
	case MessageTypeChatFocus:
		// check if ChatId is a valid ulid
		if _, err := ulid.Parse(message.ChatID.String()); err != nil {
			log.Printf("ScalableHub: Invalid ChatID in ChatFocus message: %s", message.ChatID)
			return
		}
		sender.activeChat = message.ChatID.String()

	case MessageTypeChatBlur:
		sender.activeChat = ""
	case MessageTypeReadReceipt:
		h.handleReadReceipt(message, sender)
	case MessageTypeTypingStart, MessageTypeTypingStop:
		if _, err := ulid.Parse(message.ChatID.String()); err != nil {
			log.Printf("ScalableHub: Invalid ChatID in TypingIndicator message: %s", message.ChatID)
			return
		}

		isTyping := message.Type == MessageTypeTypingStart
		h.wsServer.HandleTypingIndicator(sender.UserID, message.ChatID, isTyping)

	case MessageTypeGetMessages:
		if message.Metadata != nil {
			if request, ok := message.Metadata.(GetMessagesRequest); ok {
				h.wsServer.HandleGetMessages(sender.UserID, request)
			}
		}
	case MessageTypeChat, MessageTypeFile:
		switch message.ChatType {
		case ChatTypePersonal:
			h.handlePersonalMessage(message, sender)
		case ChatTypeGroup:
			h.handleGroupMessage(message, sender)
		}
	}
}

// handlePersonalMessage handles one-on-one chat messages
func (h *ScalableHub) handlePersonalMessage(message Message, sender *Client) {
	if message.To == nil {
		return
	}

	var err error
	if message.Type == MessageTypeFile && message.File != nil {
		err = h.wsServer.SendPersonalFileMessageWithID(message.ID, message.ChatID, sender.UserID, *message.To, *message.File, message.Content)
	} else {
		err = h.wsServer.SendPersonalMessageWithID(message.ID, message.ChatID, sender.UserID, *message.To, message.Content)
	}

	if err != nil {
		errorMsg := Message{
			Type:      MessageTypeError,
			Content:   "Failed to send message: " + err.Error(),
			From:      sender.UserID,
			Timestamp: message.Timestamp,
		}
		errorMsgID, _ := ulid.New(ulid.Now(), nil)
		errorMsg.ID = errorMsgID
		h.SendToUser(sender.UserID, errorMsg)
	}
}

// handleGroupMessage handles group chat messages
func (h *ScalableHub) handleGroupMessage(message Message, sender *Client) {
	if _, err := ulid.Parse(message.ChatID.String()); err != nil {
		log.Printf("ScalableHub: Invalid ChatID in group message: %s", message.ChatID)
		return
	}

	var err error
	if message.Type == MessageTypeFile && message.File != nil {
		err = h.wsServer.SendGroupFileMessage(sender.UserID, message.ChatID, *message.File, message.Content)
	} else {
		err = h.wsServer.SendGroupMessage(sender.UserID, message.ChatID, message.Content)
	}

	if err != nil {
		errorMsg := Message{
			Type:      MessageTypeError,
			Content:   "Failed to send group message: " + err.Error(),
			From:      sender.UserID,
			Timestamp: message.Timestamp,
		}
		errorMsgID, _ := ulid.New(ulid.Now(), nil)
		errorMsg.ID = errorMsgID
		h.SendToUser(sender.UserID, errorMsg)
	}
}

// handleReadReceipt processes read receipt messages from clients
func (h *ScalableHub) handleReadReceipt(message Message, sender *Client) {
	var chatID, lastReadMessageID string

	// First try to get data from Metadata (new proper format)
	if message.Metadata != nil {
		if receipt, ok := message.Metadata.(ReadReceiptRequest); ok {
			chatID = receipt.ChatID
			lastReadMessageID = receipt.LastReadMessageID
		} else if receiptMap, ok := message.Metadata.(map[string]interface{}); ok {
			if cID, hasChat := receiptMap["chatId"].(string); hasChat {
				chatID = cID
			}
			if lmID, hasMsg := receiptMap["lastReadMessageId"].(string); hasMsg {
				lastReadMessageID = lmID
			}
		}
	}

	// Fallback to using Content field if lastReadMessageID is missing
	if lastReadMessageID == "" && message.Content != "" {
		lastReadMessageID = message.Content
	}

	if chatID == "" || lastReadMessageID == "" {
		log.Printf("ScalableHub: Invalid read receipt data - chatID: %s, lastReadMessageID: %s", chatID, lastReadMessageID)
		return
	}

	h.AddReadReceiptJob(sender.UserID, chatID, lastReadMessageID)
}

// CreateRoom creates a new group chat room
func (h *ScalableHub) CreateRoom(roomID, name string, createdBy ulid.ULID, members []ulid.ULID) *Room {
	h.roomMutex.Lock()
	defer h.roomMutex.Unlock()

	memberMap := make(map[ulid.ULID]struct{})
	for _, member := range members {
		memberMap[member] = struct{}{}
	}
	// Ensure creator is in the room
	memberMap[createdBy] = struct{}{}

	room := &Room{
		ID:        roomID,
		Name:      name,
		Type:      ChatTypeGroup,
		Members:   memberMap,
		Clients:   make(map[*Client]struct{}),
		CreatedBy: createdBy,
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}

	h.rooms[roomID] = room

	// Update roomMembers tracking
	if h.roomMembers[roomID] == nil {
		h.roomMembers[roomID] = make(map[ulid.ULID]bool)
	}
	for member := range memberMap {
		h.roomMembers[roomID][member] = true
	}

	return room
}

// GetRoom returns a room by its ID
func (h *ScalableHub) GetRoom(roomID string) (*Room, bool) {
	h.roomMutex.RLock()
	defer h.roomMutex.RUnlock()

	room, exists := h.rooms[roomID]
	return room, exists
}

// AddClientToRoom adds a client to a room for receiving messages
func (h *ScalableHub) AddClientToRoom(client *Client, roomID string) {
	h.roomMutex.Lock()
	defer h.roomMutex.Unlock()

	if room, exists := h.rooms[roomID]; exists {
		room.Clients[client] = struct{}{}
	}
}

// RemoveClientFromRoom removes a client from a room
func (h *ScalableHub) RemoveClientFromRoom(client *Client, roomID string) {
	h.roomMutex.Lock()
	defer h.roomMutex.Unlock()

	if room, exists := h.rooms[roomID]; exists {
		delete(room.Clients, client)
	}
}

// User status methods for interface compatibility

// IsUserOnline checks if a user has any active connections
func (h *ScalableHub) IsUserOnline(userID ulid.ULID) bool {
	shardIndex := h.GetUserShard(userID)
	shard := h.clientShards[shardIndex]

	shard.mu.RLock()
	defer shard.mu.RUnlock()

	clients, exists := shard.clientsByUser[userID]
	return exists && len(clients) > 0
}

// GetOnlineUsers returns a list of all currently online users
func (h *ScalableHub) GetOnlineUsers() []ulid.ULID {
	var onlineUsers []ulid.ULID

	for _, shard := range h.clientShards {
		shard.mu.RLock()
		for userID, clients := range shard.clientsByUser {
			if len(clients) > 0 {
				onlineUsers = append(onlineUsers, userID)
			}
		}
		shard.mu.RUnlock()
	}

	return onlineUsers
}

// GetUserConnectionCount returns the number of active connections for a user
func (h *ScalableHub) GetUserConnectionCount(userID ulid.ULID) int {
	shardIndex := h.GetUserShard(userID)
	shard := h.clientShards[shardIndex]

	shard.mu.RLock()
	defer shard.mu.RUnlock()

	if clients, exists := shard.clientsByUser[userID]; exists {
		return len(clients)
	}
	return 0
}

// GetOnlineUserCount returns the total number of online users
func (h *ScalableHub) GetOnlineUserCount() int {
	count := 0
	for _, shard := range h.clientShards {
		shard.mu.RLock()
		count += len(shard.clientsByUser)
		shard.mu.RUnlock()
	}
	return count
}

// IsUserActivelyViewingChat checks if user is actively viewing a specific chat
func (h *ScalableHub) IsUserActivelyViewingChat(userID ulid.ULID, chatID string) bool {
	shardIndex := h.GetUserShard(userID)
	shard := h.clientShards[shardIndex]

	shard.mu.RLock()
	defer shard.mu.RUnlock()

	if clients, exists := shard.clientsByUser[userID]; exists {
		for _, client := range clients {
			if client.activeChat == chatID {
				return true
			}
		}
	}
	return false
}

// Run starts the main processing loop (compatibility with Hub interface)
func (h *ScalableHub) Run() {
	// ScalableHub uses Start() instead of Run(), but we need this for interface compatibility
	h.Start()

	// Keep running until context is cancelled
	<-h.ctx.Done()

	// Stop all workers and processes
	h.Stop()
}
