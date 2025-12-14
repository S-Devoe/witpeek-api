package ws

import (
	"context"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/oklog/ulid"
)

type Hub struct {
	clients       map[*Client]struct{}
	clientsByUser map[ulid.ULID]map[*Client]struct{}
	rooms         map[string]*Room         // Group chat rooms
	personalChats map[string]*PersonalChat // Personal chats by chat ID
	register      chan *Client
	unregister    chan *Client
	broadcast     chan Message
	mu            sync.RWMutex // Mutex to protect the maps
	wsServer      *WSServer    // Reference to WSServer for offline message handling
}

func NewHub() *Hub {
	return &Hub{
		clients:       make(map[*Client]struct{}),
		clientsByUser: make(map[ulid.ULID]map[*Client]struct{}),
		rooms:         make(map[string]*Room),
		personalChats: make(map[string]*PersonalChat),
		broadcast:     make(chan Message),
		register:      make(chan *Client),
		unregister:    make(chan *Client),
		mu:            sync.RWMutex{},
		wsServer:      nil, // Will be set later
	}
}

// SetWSServer sets the WebSocket server reference for offline message handling
func (h *Hub) SetWSServer(server *WSServer) {
	h.wsServer = server
}

func (h *Hub) Run() {
	for {
		select {
		case client := <-h.register:
			h.mu.Lock()
			h.clients[client] = struct{}{}
			// Initialize user map if doesn't exist
			if h.clientsByUser[client.UserID] == nil {
				h.clientsByUser[client.UserID] = make(map[*Client]struct{})
			}
			h.clientsByUser[client.UserID][client] = struct{}{}
			h.mu.Unlock()

		case client := <-h.unregister:
			h.mu.Lock()
			if _, ok := h.clients[client]; ok {
				close(client.send)
				delete(h.clients, client)
				// Remove from user map
				if userClients, exists := h.clientsByUser[client.UserID]; exists {
					delete(userClients, client)
					if len(userClients) == 0 {
						delete(h.clientsByUser, client.UserID)
					}
				}
			}
			h.mu.Unlock()

		case message := <-h.broadcast:
			h.mu.RLock()
			for client := range h.clients {
				select {
				case client.send <- message:
				default:
					close(client.send)
					delete(h.clients, client)
				}
			}
			h.mu.RUnlock()
		}
	}
}

// HandleMessage routes messages based on chat type and saves to database
func (h *Hub) HandleMessage(message Message, sender *Client) {
	if h.wsServer == nil {
		return // No WSServer reference, can't save to database
	}

	switch message.Type {
	case MessageTypeChatFocus:
		// Handle user focusing on a chat

		sender.activeChat = message.ChatID.String()
		// Read receipts are now handled automatically by the frontend

	case MessageTypeChatBlur:
		// Handle user leaving/unfocusing a chat
		sender.activeChat = ""
	case MessageTypeReadReceipt:
		// Handle read receipt from client
		h.handleReadReceipt(message, sender)
	case MessageTypeMarkAsRead:
		// Handle explicit mark as read requests - replaced with automatic read receipts
		// Read receipts are now handled automatically by the frontend
	case MessageTypeStatusUpdate:
		// Handle read status updates - replaced with automatic read receipts
		// Read receipts are now handled automatically by the frontend
	case MessageTypeTypingStart, MessageTypeTypingStop:
		// Handle typing indicators

		isTyping := message.Type == MessageTypeTypingStart
		log.Printf("Hub: Processing typing indicator - from: %s, chatID: %s, isTyping: %v", sender.UserID, message.ChatID, isTyping)
		h.wsServer.HandleTypingIndicator(sender.UserID, message.ChatID, isTyping)

	case MessageTypeGetMessages:
		// Handle pagination requests for messages
		if message.Metadata != nil {
			if request, ok := message.Metadata.(GetMessagesRequest); ok {
				h.wsServer.HandleGetMessages(sender.UserID, request)
			} else if requestMap, ok := message.Metadata.(map[string]interface{}); ok {
				// Handle case where metadata comes as map (from JSON)
				request := GetMessagesRequest{
					ChatID: requestMap["chat_id"].(string),
					Cursor: requestMap["cursor"].(string),
					Limit:  int32(requestMap["limit"].(float64)),
				}
				h.wsServer.HandleGetMessages(sender.UserID, request)
			}
		}
	case MessageTypeGetFileMessages:
		// Handle pagination requests for file messages
		if message.Metadata != nil {
			if request, ok := message.Metadata.(GetFileMessagesRequest); ok {
				h.wsServer.HandleGetFileMessages(sender.UserID, request)
			} else if requestMap, ok := message.Metadata.(map[string]interface{}); ok {
				// Handle case where metadata comes as map (from JSON)
				request := GetFileMessagesRequest{
					ChatID: requestMap["chat_id"].(string),
					Cursor: requestMap["cursor"].(string),
					Limit:  int32(requestMap["limit"].(float64)),
				}
				h.wsServer.HandleGetFileMessages(sender.UserID, request)
			}
		}
	case MessageTypeChat, MessageTypeFile:
		// Handle regular chat messages
		switch message.ChatType {
		case ChatTypePersonal:
			h.handlePersonalMessage(message, sender)
		case ChatTypeGroup:
			h.handleGroupMessage(message, sender)
		}
	}
}

// handlePersonalMessage handles one-on-one chat messages with database integration
func (h *Hub) handlePersonalMessage(message Message, sender *Client) {

	if message.To == nil {
		return // Personal messages must have a recipient
	}

	// Use WSServer to send the message (which handles database saving)
	var err error
	if message.Type == MessageTypeFile && message.File != nil {
		err = h.wsServer.SendPersonalFileMessageWithID(message.ID, message.ChatID, sender.UserID, *message.To, *message.File, message.Content)
	} else {
		err = h.wsServer.SendPersonalMessageWithID(message.ID, message.ChatID, sender.UserID, *message.To, message.Content)
	}

	if err != nil {
		log.Printf("DEBUG: Error sending message: %v", err)
		// Send error back to sender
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

// handleGroupMessage handles group chat messages with database integration
func (h *Hub) handleGroupMessage(message Message, sender *Client) {
	//verify the chat ID is a valid ulid
	if _, err := ulid.Parse(message.ChatID.String()); err != nil {
		log.Printf("Hub: Invalid chat ID format - from: %s, chatID: %s, error: %v", sender.UserID, message.ChatID, err)
		return
	}

	h.mu.RLock()
	room, exists := h.rooms[message.ChatID.String()]
	h.mu.RUnlock()

	if !exists {
		return // Room doesn't exist
	}

	// Check if sender is a member of the room
	if _, isMember := room.Members[sender.UserID]; !isMember {
		return // Sender is not a member of this room
	}

	// Use WSServer to send the group message (which handles database saving)
	var err error
	if message.Type == MessageTypeFile && message.File != nil {
		err = h.wsServer.SendGroupFileMessage(sender.UserID, message.ChatID, *message.File, message.Content)
	} else {
		err = h.wsServer.SendGroupMessage(sender.UserID, message.ChatID, message.Content)
	}

	if err != nil {
		// Send error back to sender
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

// SendToUser sends a message to a specific user (all their connected clients)
func (h *Hub) SendToUser(userID ulid.ULID, message Message) {
	h.mu.RLock()
	defer h.mu.RUnlock()

	if clients, exists := h.clientsByUser[userID]; exists {
		for client := range clients {
			select {
			case client.send <- message:
			default:
				close(client.send)
				delete(h.clients, client)
				delete(clients, client)
			}
		}
	}
}

// SendToRoom sends a message to all members of a room
func (h *Hub) SendToRoom(roomID string, message Message) {
	h.mu.RLock()
	room, exists := h.rooms[roomID]
	h.mu.RUnlock()

	if !exists {
		return
	}

	// Send to all room members
	for memberID := range room.Members {
		h.SendToUser(memberID, message)
	}
}

// BroadcastToAll sends a message to all connected clients
func (h *Hub) BroadcastToAll(message Message) {
	h.mu.RLock()
	defer h.mu.RUnlock()

	for client := range h.clients {
		select {
		case client.send <- message:
		default:
			close(client.send)
			delete(h.clients, client)
			if clientMap, exists := h.clientsByUser[client.UserID]; exists {
				delete(clientMap, client)
			}
		}
	}
}

// SendToUserDistributed sends a message to a user locally and via Redis
func (s *WSServer) SendToUserDistributed(userID ulid.ULID, message Message) {
	// Enrich message with sender information before sending
	s.enrichMessageWithSenderInfo(&message)

	// Send locally first
	s.Hub.SendToUser(userID, message)

	// Publish to RabbitMQ for other servers (with server ID to prevent echo)
	if s.Deps.RabbitMQClient != nil {
		broadcast := WSBroadcast{
			Type:     "user",
			UserID:   userID.String(),
			Message:  message,
			ServerID: s.ServerID,
		}
		PublishWSToRabbitMQ(context.Background(), s.Deps.RabbitMQClient, broadcast)
	}
} // SendToRoomDistributed sends a message to a room locally and via RabbitMQ
func (s *WSServer) SendToRoomDistributed(roomID string, message Message) {

	// Send locally first
	s.Hub.SendToRoom(roomID, message)

	// Publish to RabbitMQ for other servers (with server ID to prevent echo)
	if s.Deps.RabbitMQClient != nil {
		// log.Printf("DEBUG: Publishing room message to RabbitMQ for cross-server delivery")
		broadcast := WSBroadcast{
			Type:     "room",
			RoomID:   roomID,
			Message:  message,
			ServerID: s.ServerID,
		}
		PublishWSToRabbitMQ(context.Background(), s.Deps.RabbitMQClient, broadcast)
	}
}

// BroadcastToAllDistributed broadcasts a message to all clients locally and via RabbitMQ
func (s *WSServer) BroadcastToAllDistributed(message Message) {
	// Send locally first
	s.Hub.BroadcastToAll(message)

	// Publish to RabbitMQ for other servers (with server ID to prevent echo)
	if s.Deps.RabbitMQClient != nil {
		broadcast := WSBroadcast{
			Type:     "global",
			Message:  message,
			ServerID: s.ServerID,
		}
		PublishWSToRabbitMQ(context.Background(), s.Deps.RabbitMQClient, broadcast)
	}
}

// CreateRoom creates a new group chat room
func (s *WSServer) CreateRoom(roomID, name string, createdBy ulid.ULID, members []ulid.ULID) *Room {
	return s.Hub.CreateRoom(roomID, name, createdBy, members)
}

// JoinRoom adds a user to a room
func (s *WSServer) JoinRoom(roomID string, userID ulid.ULID) error {
	return s.Hub.JoinRoom(roomID, userID)
}

// LeaveRoom removes a user from a room
func (s *WSServer) LeaveRoom(roomID string, userID ulid.ULID) error {
	return s.Hub.LeaveRoom(roomID, userID)
}

// GetRoom returns a room by its ID
func (h *Hub) GetRoom(roomID string) (*Room, bool) {
	h.mu.RLock()
	defer h.mu.RUnlock()

	room, exists := h.rooms[roomID]
	return room, exists
}

// AddClientToRoom adds a client to a room for receiving messages
func (h *Hub) AddClientToRoom(client *Client, roomID string) {
	h.mu.Lock()
	defer h.mu.Unlock()

	if room, exists := h.rooms[roomID]; exists {
		room.Clients[client] = struct{}{}
	}
}

// RemoveClientFromRoom removes a client from a room
func (h *Hub) RemoveClientFromRoom(client *Client, roomID string) {
	h.mu.Lock()
	defer h.mu.Unlock()

	if room, exists := h.rooms[roomID]; exists {
		delete(room.Clients, client)
	}
}

// Stop gracefully shuts down the hub (for interface compatibility)
func (h *Hub) Stop() {
	// Basic hub doesn't have a formal stop mechanism
	// In production, you might want to add proper cleanup here
}

// CreateRoom creates a new group chat room
func (h *Hub) CreateRoom(roomID, name string, createdBy ulid.ULID, members []ulid.ULID) *Room {
	h.mu.Lock()
	defer h.mu.Unlock()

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
	return room
}

// JoinRoom adds a user to a room
func (h *Hub) JoinRoom(roomID string, userID ulid.ULID) error {
	h.mu.Lock()
	defer h.mu.Unlock()

	room, exists := h.rooms[roomID]
	if !exists {
		return fmt.Errorf("room %s does not exist", roomID)
	}

	room.Members[userID] = struct{}{}
	room.UpdatedAt = time.Now()
	return nil
}

// LeaveRoom removes a user from a room
func (h *Hub) LeaveRoom(roomID string, userID ulid.ULID) error {
	h.mu.Lock()
	defer h.mu.Unlock()

	room, exists := h.rooms[roomID]
	if !exists {
		return fmt.Errorf("room %s does not exist", roomID)
	}

	delete(room.Members, userID)
	room.UpdatedAt = time.Now()
	return nil
}

// IsUserOnline checks if a user has any active connections
func (h *Hub) IsUserOnline(userID ulid.ULID) bool {
	h.mu.RLock()
	defer h.mu.RUnlock()

	clients, exists := h.clientsByUser[userID]
	return exists && len(clients) > 0
}

// GetOnlineUsers returns a list of all currently online users
func (h *Hub) GetOnlineUsers() []ulid.ULID {
	h.mu.RLock()
	defer h.mu.RUnlock()

	users := make([]ulid.ULID, 0, len(h.clientsByUser))
	for userID, clients := range h.clientsByUser {
		if len(clients) > 0 {
			users = append(users, userID)
		}
	}
	return users
}

// GetUserConnectionCount returns the number of active connections for a user
func (h *Hub) GetUserConnectionCount(userID ulid.ULID) int {
	h.mu.RLock()
	defer h.mu.RUnlock()

	if clients, exists := h.clientsByUser[userID]; exists {
		return len(clients)
	}
	return 0
}

// GetOnlineUserCount returns the total number of online users
func (h *Hub) GetOnlineUserCount() int {
	h.mu.RLock()
	defer h.mu.RUnlock()

	return len(h.clientsByUser)
}

// GetTotalConnectionCount returns the total number of active connections
func (h *Hub) GetTotalConnectionCount() int {
	h.mu.RLock()
	defer h.mu.RUnlock()

	return len(h.clients)
}

// IsUserActivelyViewingChat checks if user is actively viewing a specific chat
func (h *Hub) IsUserActivelyViewingChat(userID ulid.ULID, chatID string) bool {
	h.mu.RLock()
	defer h.mu.RUnlock()

	if clients, exists := h.clientsByUser[userID]; exists {
		for client := range clients {
			if client.activeChat == chatID {
				return true
			}
		}
	}
	return false
}

// handleReadReceipt processes read receipt messages
func (h *Hub) handleReadReceipt(message Message, sender *Client) {
	if message.Metadata == nil {
		log.Printf("Hub: Read receipt missing metadata for user %s", sender.UserID)
		return
	}

	var readReceipt ReadReceiptRequest
	if receipt, ok := message.Metadata.(ReadReceiptRequest); ok {
		readReceipt = receipt
	} else if receiptMap, ok := message.Metadata.(map[string]interface{}); ok {
		if chatID, hasChat := receiptMap["chatId"].(string); hasChat {
			readReceipt.ChatID = chatID
		}
		if lastMsgID, hasMsg := receiptMap["lastReadMessageId"].(string); hasMsg {
			readReceipt.LastReadMessageID = lastMsgID
		}
	} else {
		log.Printf("Hub: Invalid read receipt metadata format for user %s", sender.UserID)
		return
	}

	if readReceipt.ChatID == "" || readReceipt.LastReadMessageID == "" {
		return
	}

	// Process read receipt through WSServer
	h.wsServer.HandleMarkMessagesAsReadUpTo(sender.UserID, readReceipt.ChatID, readReceipt.LastReadMessageID)
}

// RegisterClient implements HubInterface
func (h *Hub) RegisterClient(client *Client) {
	h.register <- client
}

// UnregisterClient implements HubInterface
func (h *Hub) UnregisterClient(client *Client) {
	h.unregister <- client
}
