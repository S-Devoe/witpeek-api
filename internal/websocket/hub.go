package ws

import (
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
		if message.RoomID != nil {
			sender.activeChat = *message.RoomID
			// Read receipts are now handled automatically by the frontend
		}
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
		if message.RoomID != nil {
			isTyping := message.Type == MessageTypeTypingStart
			h.wsServer.HandleTypingIndicator(sender.UserID, *message.RoomID, isTyping)
		}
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
	log.Printf("DEBUG: handlePersonalMessage called - messageID: %s, from: %s, to: %s, content: %s", message.ID, sender.UserID, message.To, message.Content)

	if message.To == nil {
		log.Printf("DEBUG: Personal message has no recipient, returning")
		return // Personal messages must have a recipient
	}

	// Use WSServer to send the message (which handles database saving)
	var err error
	if message.Type == MessageTypeFile && message.File != nil {
		log.Printf("DEBUG: Calling SendPersonalFileMessage")
		err = h.wsServer.SendPersonalFileMessageWithID(message.ID, sender.UserID, *message.To, *message.File, message.Content)
	} else {
		log.Printf("DEBUG: Calling SendPersonalMessage")
		err = h.wsServer.SendPersonalMessageWithID(message.ID, sender.UserID, *message.To, message.Content)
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
	} else {
		log.Printf("DEBUG: Message sent successfully, no error to report")
	}
}

// handleGroupMessage handles group chat messages with database integration
func (h *Hub) handleGroupMessage(message Message, sender *Client) {
	if message.RoomID == nil {
		return // Group messages must have a room ID
	}

	h.mu.RLock()
	room, exists := h.rooms[*message.RoomID]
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
		err = h.wsServer.SendGroupFileMessage(sender.UserID, *message.RoomID, *message.File, message.Content)
	} else {
		err = h.wsServer.SendGroupMessage(sender.UserID, *message.RoomID, message.Content)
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
	log.Printf("DEBUG: SendToUserDistributed called - userID: %s, messageID: %s, from: %s", userID, message.ID, message.From)

	// Enrich message with sender information before sending
	s.enrichMessageWithSenderInfo(&message)

	// Send locally first
	s.Hub.SendToUser(userID, message)

	// Publish to Redis for other servers (with server ID to prevent echo)
	if s.Deps.RedisClient != nil {
		log.Printf("DEBUG: Publishing to Redis for cross-server delivery")
		broadcast := WSBroadcast{
			Type:     "user",
			UserID:   userID.String(),
			Message:  message,
			ServerID: s.ServerID,
		}
		PublishWS(s.Deps.RedisClient, broadcast)
	}
} // SendToRoomDistributed sends a message to a room locally and via Redis
func (s *WSServer) SendToRoomDistributed(roomID string, message Message) {
	log.Printf("DEBUG: SendToRoomDistributed called - roomID: %s, messageID: %s", roomID, message.ID)

	// Send locally first
	s.Hub.SendToRoom(roomID, message)

	// Publish to Redis for other servers (with server ID to prevent echo)
	if s.Deps.RedisClient != nil {
		log.Printf("DEBUG: Publishing room message to Redis for cross-server delivery")
		broadcast := WSBroadcast{
			Type:     "room",
			RoomID:   roomID,
			Message:  message,
			ServerID: s.ServerID,
		}
		PublishWS(s.Deps.RedisClient, broadcast)
	}
}

// BroadcastToAllDistributed broadcasts a message to all clients locally and via Redis
func (s *WSServer) BroadcastToAllDistributed(message Message) {
	// Send locally first
	s.Hub.BroadcastToAll(message)

	// Publish to Redis for other servers (with server ID to prevent echo)
	if s.Deps.RedisClient != nil {
		broadcast := WSBroadcast{
			Type:     "global",
			Message:  message,
			ServerID: s.ServerID,
		}
		PublishWS(s.Deps.RedisClient, broadcast)
	}
}

// CreateRoom creates a new group chat room
func (s *WSServer) CreateRoom(roomID, name string, createdBy ulid.ULID, members []ulid.ULID) *Room {
	s.Hub.mu.Lock()
	defer s.Hub.mu.Unlock()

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

	s.Hub.rooms[roomID] = room
	return room
}

// JoinRoom adds a user to a room
func (s *WSServer) JoinRoom(roomID string, userID ulid.ULID) bool {
	s.Hub.mu.Lock()
	defer s.Hub.mu.Unlock()

	room, exists := s.Hub.rooms[roomID]
	if !exists {
		return false
	}

	room.Members[userID] = struct{}{}
	room.UpdatedAt = time.Now()
	return true
}

// LeaveRoom removes a user from a room
func (s *WSServer) LeaveRoom(roomID string, userID ulid.ULID) bool {
	s.Hub.mu.Lock()
	defer s.Hub.mu.Unlock()

	room, exists := s.Hub.rooms[roomID]
	if !exists {
		return false
	}

	delete(room.Members, userID)
	room.UpdatedAt = time.Now()
	return true
}

// CreatePersonalChat creates or gets a personal chat between two users
func (s *WSServer) CreatePersonalChat(user1, user2 ulid.ULID) string {
	s.Hub.mu.Lock()
	defer s.Hub.mu.Unlock()

	// Create a consistent chat ID regardless of parameter order
	var chatID string
	if user1.String() < user2.String() {
		chatID = user1.String() + "_" + user2.String()
	} else {
		chatID = user2.String() + "_" + user1.String()
	}

	// Check if chat already exists
	if _, exists := s.Hub.personalChats[chatID]; !exists {
		s.Hub.personalChats[chatID] = &PersonalChat{
			ID:           chatID,
			Participant1: user1,
			Participant2: user2,
			CreatedAt:    time.Now(),
		}
	}

	return chatID
}

// IsUserOnline checks if a user is currently online (has any active connections)
func (h *Hub) IsUserOnline(userID ulid.ULID) bool {
	h.mu.RLock()
	defer h.mu.RUnlock()

	clients, exists := h.clientsByUser[userID]
	return exists && len(clients) > 0
}

// GetOnlineUsers returns a list of all currently online user IDs
func (h *Hub) GetOnlineUsers() []ulid.ULID {
	h.mu.RLock()
	defer h.mu.RUnlock()

	var onlineUsers []ulid.ULID
	for userID, clients := range h.clientsByUser {
		if len(clients) > 0 {
			onlineUsers = append(onlineUsers, userID)
		}
	}
	return onlineUsers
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

	count := 0
	for _, clients := range h.clientsByUser {
		if len(clients) > 0 {
			count++
		}
	}
	return count
}

// GetTotalConnectionCount returns the total number of active connections
func (h *Hub) GetTotalConnectionCount() int {
	h.mu.RLock()
	defer h.mu.RUnlock()

	return len(h.clients)
}

// IsUserActivelyViewingChat checks if a user is currently viewing a specific chat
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

// handleReadReceipt processes read receipt messages from clients
func (h *Hub) handleReadReceipt(message Message, sender *Client) {
	if h.wsServer == nil {
		log.Printf("No WSServer reference, cannot process read receipt")
		return
	}

	// For read receipts, the data comes in the event format where the actual data is in message metadata or as JSON in content
	// The frontend sends: { event: "read_receipt", data: { chat_id: "123", last_read_message_id: "456", ... } }

	var chatID, lastReadMessageID string

	// Try to parse data from the message - it could be in RoomID for compatibility or in content
	if message.RoomID != nil {
		chatID = *message.RoomID
	}

	// The lastReadMessageID might be in the Content field or we need to parse from metadata
	if message.Content != "" {
		lastReadMessageID = message.Content
	}

	// If we still don't have the required data, try to parse from a JSON structure in Content
	if chatID == "" || lastReadMessageID == "" {
		log.Printf("Read receipt missing required data - chatID: '%s', lastReadMessageID: '%s'", chatID, lastReadMessageID)
		log.Printf("Message details - Type: %s, Content: '%s', RoomID: %v", message.Type, message.Content, message.RoomID)
		return
	}

	log.Printf("Processing read receipt from user %s for chat %s, last read message: %s",
		sender.UserID, chatID, lastReadMessageID)

	// Use the WSServer to mark messages as read up to the specified message ID
	err := h.wsServer.HandleMarkMessagesAsReadUpTo(sender.UserID, chatID, lastReadMessageID)
	if err != nil {
		log.Printf("Failed to process read receipt: %v", err)
		// Send error back to client
		errorMsg := Message{
			Type:      MessageTypeError,
			Content:   "Failed to mark messages as read",
			From:      sender.UserID,
			Timestamp: time.Now(),
		}
		errorMsgID, _ := ulid.New(ulid.Now(), nil)
		errorMsg.ID = errorMsgID

		select {
		case sender.send <- errorMsg:
		default:
			close(sender.send)
		}
	}
}
