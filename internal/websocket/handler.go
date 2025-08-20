package ws

import (
	"context"
	"encoding/json"
	"log"
	"time"

	"github.com/gofiber/contrib/websocket"
	"github.com/gofiber/fiber/v2"
	"github.com/oklog/ulid"
	"github.com/witpeek/internal/deps"
)

type WSServer struct {
	Deps *deps.Dependencies
	Hub  *Hub
}

func NewWSServer(h *Hub, deps *deps.Dependencies) *WSServer {
	return &WSServer{
		Hub:  h,
		Deps: deps,
	}
}

// HandleWebSocket upgrades HTTP connection to WebSocket and manages client
func (s *WSServer) HandleWebSocket() fiber.Handler {
	return websocket.New(func(c *websocket.Conn) {
		// Get token from query parameter
		tokenStr := c.Query("token")
		if tokenStr == "" {
			log.Printf("Missing token parameter in WebSocket request")
			c.WriteMessage(websocket.TextMessage, []byte(`{"error":"Missing token parameter","code":"MISSING_TOKEN"}`))
			return
		}

		log.Printf("Verifying token for WebSocket connection")
		payload, err := s.Deps.TokenMaker.VerifyToken(tokenStr)
		if err != nil {
			log.Printf("Token verification failed: %v", err)
			c.WriteMessage(websocket.TextMessage, []byte(`{"error":"Invalid or expired token","code":"INVALID_TOKEN","details":"`+err.Error()+`"}`))
			return
		}

		userID, err := ulid.Parse(payload.Sub)
		if err != nil {
			log.Printf("Invalid user ID format: %v", err)
			c.WriteMessage(websocket.TextMessage, []byte(`{"error":"Invalid user ID format","code":"INVALID_USER_ID","details":"`+err.Error()+`"}`))
			return
		}

		log.Printf("WebSocket connection authenticated for user: %s", userID)

		// Create new client
		client := NewClient(userID, s.Hub, c)

		// Register client with hub
		s.Hub.register <- client

		// Notify that user is online
		s.NotifyUserOnline(userID)

		// Deliver any offline messages
		s.deliverOfflineMessages(userID)

		// Start pumps in separate goroutines
		go client.writePump()
		client.readPump(s.Hub) // This blocks until connection closes

		// Notify that user is offline when connection closes
		s.NotifyUserOffline(userID)
	})
}

// Example usage functions

// SendPersonalMessage sends a direct message between two users
func (s *WSServer) SendPersonalMessage(fromUserID, toUserID ulid.ULID, content string) {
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

	// Check if recipient is online
	isRecipientOnline := s.Hub.IsUserOnline(toUserID)

	if isRecipientOnline {
		// User is online, send via WebSocket
		s.SendToUserDistributed(toUserID, message)
	} else {
		// User is offline, store message in Redis/database for later delivery
		s.storeOfflineMessage(toUserID, message)
	}

	// Always send back to sender for confirmation
	s.Hub.SendToUser(fromUserID, message)
}

// SendPersonalFileMessage sends a file message between two users
func (s *WSServer) SendPersonalFileMessage(fromUserID, toUserID ulid.ULID, file FileAttachment, caption string) {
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

	s.Hub.SendToUser(toUserID, message)
	s.Hub.SendToUser(fromUserID, message) // Send back to sender for confirmation
}

// SendGroupMessage sends a message to a group chat room
func (s *WSServer) SendGroupMessage(fromUserID ulid.ULID, roomID, content string) {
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

	s.Hub.SendToRoom(roomID, message)
}

// SendGroupFileMessage sends a file message to a group chat room
func (s *WSServer) SendGroupFileMessage(fromUserID ulid.ULID, roomID string, file FileAttachment, caption string) {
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

	s.Hub.SendToRoom(roomID, message)
}

// NotifyUserOnline sends online status to all user's contacts
func (s *WSServer) NotifyUserOnline(userID ulid.ULID) {
	message := Message{
		Type:      MessageTypeUserOnline,
		From:      userID,
		Timestamp: time.Now(),
	}
	messageID, _ := ulid.New(ulid.Now(), nil)
	message.ID = messageID

	// You might want to implement a friends/contacts system
	// For now, this broadcasts to all connected clients
	s.Hub.broadcast <- message
}

// NotifyUserOffline sends offline status when user disconnects
func (s *WSServer) NotifyUserOffline(userID ulid.ULID) {
	message := Message{
		Type:      MessageTypeUserOffline,
		From:      userID,
		Timestamp: time.Now(),
	}
	messageID, _ := ulid.New(ulid.Now(), nil)
	message.ID = messageID

	s.Hub.broadcast <- message
}

// storeOfflineMessage stores a message for offline users using Redis
func (s *WSServer) storeOfflineMessage(userID ulid.ULID, message Message) {
	if s.Deps.RedisClient == nil {
		log.Printf("Redis not available, cannot store offline message for user %s", userID)
		return
	}

	// Store message in Redis with user-specific key
	key := "offline_messages:" + userID.String()
	messageData, err := json.Marshal(message)
	if err != nil {
		log.Printf("Failed to marshal message for offline storage: %v", err)
		return
	}

	// Add message to Redis list (LPUSH for newest first)
	err = s.Deps.RedisClient.LPush(context.Background(), key, messageData).Err()
	if err != nil {
		log.Printf("Failed to store offline message in Redis: %v", err)
		return
	}

	// Set expiration for offline messages (7 days)
	s.Deps.RedisClient.Expire(context.Background(), key, 7*24*time.Hour)

	log.Printf("Stored offline message for user %s", userID)
}

// deliverOfflineMessages delivers stored offline messages when user comes online
func (s *WSServer) deliverOfflineMessages(userID ulid.ULID) {
	if s.Deps.RedisClient == nil {
		return
	}

	key := "offline_messages:" + userID.String()

	// Get all offline messages for this user
	messages, err := s.Deps.RedisClient.LRange(context.Background(), key, 0, -1).Result()
	if err != nil {
		log.Printf("Failed to retrieve offline messages for user %s: %v", userID, err)
		return
	}

	if len(messages) == 0 {
		return
	}

	log.Printf("Delivering %d offline messages to user %s", len(messages), userID)

	// Deliver messages in reverse order (oldest first)
	for i := len(messages) - 1; i >= 0; i-- {
		var message Message
		if err := json.Unmarshal([]byte(messages[i]), &message); err != nil {
			log.Printf("Failed to unmarshal offline message: %v", err)
			continue
		}

		// Send the offline message to the now-online user
		s.Hub.SendToUser(userID, message)
	}

	// Clear delivered messages from Redis
	s.Deps.RedisClient.Del(context.Background(), key)
}
