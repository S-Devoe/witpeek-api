package ws

import (
	"log"
	"net/http"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/adaptor"
	"github.com/gorilla/websocket"
	"github.com/oklog/ulid"
)

var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool {
		return true // Allow connections from any origin in development
	},
}

// HandleWebSocket upgrades HTTP connection to WebSocket and manages client
func HandleWebSocket(hub *Hub) fiber.Handler {
	return adaptor.HTTPHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Get user ID from query params
		userIDStr := r.URL.Query().Get("user_id")
		if userIDStr == "" {
			http.Error(w, "Missing user_id parameter", http.StatusBadRequest)
			return
		}

		userID, err := ulid.Parse(userIDStr)
		if err != nil {
			http.Error(w, "Invalid user_id format", http.StatusBadRequest)
			return
		}

		// Upgrade connection to WebSocket
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			log.Printf("WebSocket upgrade failed: %v", err)
			return
		}

		// Create new client
		client := NewClient(userID, hub, conn)

		// Register client with hub
		hub.register <- client

		// Notify that user is online
		hub.NotifyUserOnline(userID)

		// Start pumps in separate goroutines
		go client.writePump()
		client.readPump(hub) // This blocks until connection closes

		// Notify that user is offline when connection closes
		hub.NotifyUserOffline(userID)
	}))
}

// Example usage functions

// SendPersonalMessage sends a direct message between two users
func (h *Hub) SendPersonalMessage(fromUserID, toUserID ulid.ULID, content string) {
	message := Message{
		Type:      MessageTypeChat,
		ChatType:  ChatTypePersonal,
		Content:   content,
		From:      fromUserID,
		To:        &toUserID,
		Timestamp: time.Now(),
	}
	messageID, _ := ulid.New(ulid.Now(), nil)
	message.ID = messageID

	h.SendToUser(toUserID, message)
	h.SendToUser(fromUserID, message) // Send back to sender for confirmation
}

// SendPersonalFileMessage sends a file message between two users
func (h *Hub) SendPersonalFileMessage(fromUserID, toUserID ulid.ULID, file FileAttachment, caption string) {
	message := Message{
		Type:      MessageTypeFile,
		ChatType:  ChatTypePersonal,
		Content:   caption, // Optional caption for the file
		File:      &file,
		From:      fromUserID,
		To:        &toUserID,
		Timestamp: time.Now(),
	}
	messageID, _ := ulid.New(ulid.Now(), nil)
	message.ID = messageID

	h.SendToUser(toUserID, message)
	h.SendToUser(fromUserID, message) // Send back to sender for confirmation
}

// SendGroupMessage sends a message to a group chat room
func (h *Hub) SendGroupMessage(fromUserID ulid.ULID, roomID, content string) {
	message := Message{
		Type:      MessageTypeChat,
		ChatType:  ChatTypeGroup,
		Content:   content,
		From:      fromUserID,
		RoomID:    &roomID,
		Timestamp: time.Now(),
	}
	messageID, _ := ulid.New(ulid.Now(), nil)
	message.ID = messageID

	h.SendToRoom(roomID, message)
}

// SendGroupFileMessage sends a file message to a group chat room
func (h *Hub) SendGroupFileMessage(fromUserID ulid.ULID, roomID string, file FileAttachment, caption string) {
	message := Message{
		Type:      MessageTypeFile,
		ChatType:  ChatTypeGroup,
		Content:   caption, // Optional caption for the file
		File:      &file,
		From:      fromUserID,
		RoomID:    &roomID,
		Timestamp: time.Now(),
	}
	messageID, _ := ulid.New(ulid.Now(), nil)
	message.ID = messageID

	h.SendToRoom(roomID, message)
}

// NotifyUserOnline sends online status to all user's contacts
func (h *Hub) NotifyUserOnline(userID ulid.ULID) {
	message := Message{
		Type:      MessageTypeUserOnline,
		From:      userID,
		Timestamp: time.Now(),
	}
	messageID, _ := ulid.New(ulid.Now(), nil)
	message.ID = messageID

	// You might want to implement a friends/contacts system
	// For now, this broadcasts to all connected clients
	h.broadcast <- message
}

// NotifyUserOffline sends offline status when user disconnects
func (h *Hub) NotifyUserOffline(userID ulid.ULID) {
	message := Message{
		Type:      MessageTypeUserOffline,
		From:      userID,
		Timestamp: time.Now(),
	}
	messageID, _ := ulid.New(ulid.Now(), nil)
	message.ID = messageID

	h.broadcast <- message
}
