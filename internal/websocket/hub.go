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
	}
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

	// Send to the recipient if they're online
	h.SendToUser(*message.To, message)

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
func (h *Hub) JoinRoom(roomID string, userID ulid.ULID) bool {
	h.mu.Lock()
	defer h.mu.Unlock()

	room, exists := h.rooms[roomID]
	if !exists {
		return false
	}

	room.Members[userID] = struct{}{}
	room.UpdatedAt = time.Now()
	return true
}

// LeaveRoom removes a user from a room
func (h *Hub) LeaveRoom(roomID string, userID ulid.ULID) bool {
	h.mu.Lock()
	defer h.mu.Unlock()

	room, exists := h.rooms[roomID]
	if !exists {
		return false
	}

	delete(room.Members, userID)
	room.UpdatedAt = time.Now()
	return true
}

// CreatePersonalChat creates or gets a personal chat between two users
func (h *Hub) CreatePersonalChat(user1, user2 ulid.ULID) string {
	h.mu.Lock()
	defer h.mu.Unlock()

	// Create a consistent chat ID regardless of parameter order
	var chatID string
	if user1.String() < user2.String() {
		chatID = user1.String() + "_" + user2.String()
	} else {
		chatID = user2.String() + "_" + user1.String()
	}

	// Check if chat already exists
	if _, exists := h.personalChats[chatID]; !exists {
		h.personalChats[chatID] = &PersonalChat{
			ID:           chatID,
			Participant1: user1,
			Participant2: user2,
			CreatedAt:    time.Now(),
		}
	}

	return chatID
}
