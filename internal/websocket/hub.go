package ws

import (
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

// HandleMessage routes messages based on chat type
func (h *Hub) HandleMessage(message Message, sender *Client) {
	switch message.ChatType {
	case ChatTypePersonal:
		h.handlePersonalMessage(message, sender)
	case ChatTypeGroup:
		h.handleGroupMessage(message, sender)
	}
}

// handlePersonalMessage handles one-on-one chat messages
func (h *Hub) handlePersonalMessage(message Message, sender *Client) {
	if message.To == nil {
		return // Personal messages must have a recipient
	}

	// Check if recipient is online
	isRecipientOnline := h.IsUserOnline(*message.To)

	if isRecipientOnline {
		// Send to the recipient if they're online
		h.SendToUser(*message.To, message)
	} else if h.wsServer != nil {
		// Store message for offline delivery
		h.wsServer.storeOfflineMessage(*message.To, message)
	}

	// Also send back to sender for confirmation (optional)
	h.SendToUser(sender.UserID, message)
}

// handleGroupMessage handles group chat messages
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

	// Send message to all room members
	h.SendToRoom(*message.RoomID, message)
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
	// Send locally first
	s.Hub.SendToUser(userID, message)

	// Publish to Redis if available
	if s.Deps.RedisClient != nil {
		broadcast := WSBroadcast{
			Type:    "user",
			UserID:  userID.String(),
			Message: message,
		}
		PublishWS(s.Deps.RedisClient, broadcast)
	}
}

// SendToRoomDistributed sends a message to a room locally and via Redis
func (s *WSServer) SendToRoomDistributed(roomID string, message Message) {
	// Send locally first
	s.Hub.SendToRoom(roomID, message)

	// Publish to Redis if available
	if s.Deps.RedisClient != nil {
		broadcast := WSBroadcast{
			Type:    "room",
			RoomID:  roomID,
			Message: message,
		}
		PublishWS(s.Deps.RedisClient, broadcast)
	}
}

// BroadcastToAllDistributed broadcasts a message to all clients locally and via Redis
func (s *WSServer) BroadcastToAllDistributed(message Message) {
	// Send locally first
	s.Hub.BroadcastToAll(message)

	// Publish to Redis if available
	if s.Deps.RedisClient != nil {
		broadcast := WSBroadcast{
			Type:    "global",
			Message: message,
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
