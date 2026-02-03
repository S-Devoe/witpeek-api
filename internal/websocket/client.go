package ws

import (
	"encoding/json"
	"log"
	"time"

	"github.com/gofiber/contrib/websocket"
	"github.com/oklog/ulid"
	"github.com/witpeek/helpers"
)

const (

	// This sets the maximum time your server will wait when trying to send (write) a message to the client.
	// If the message can’t be sent in 30 seconds (e.g. slow connection), the connection will likely be closed.
	writeWait = 30 * time.Second

	// After sending a ping, the server expects a pong response from the client within 60 seconds.
	// If the server doesn’t receive a pong in time, it assumes the connection is dead and will close it.
	pongWait = 60 * time.Second

	// The server sends a ping every 36 seconds (because 60 × 0.6 = 36).
	// This keeps the connection alive and tests whether the client is still responsive.
	// It must be less than pongWait, so the server doesn't accidentally time itself out before the pong has a chance to return.
	pingPeriod = (pongWait * 6) / 10

	// This sets the maximum size (in bytes) of a message the server will accept from a client.
	// In this case, it’s 8,192 bytes.
	// It helps prevent abuse or overflow by restricting how much data clients can send at once.
	maxMessageSize = 8 * 1024 // 8 KB
)

type Client struct {
	ID         ulid.ULID    // Add client ID
	hub        HubInterface // Changed from *Hub to HubInterface
	conn       *websocket.Conn
	send       chan Message
	done       chan struct{}
	UserID     ulid.ULID
	rooms      map[string]struct{} // Track which rooms client is in
	activeChat string              // Track which chat user is currently viewing
}

// NewClient creates a new client
func NewClient(userID ulid.ULID, hub HubInterface, conn *websocket.Conn) *Client {
	clientID, _ := helpers.GenerateULID()
	return &Client{
		ID:     clientID,
		hub:    hub,
		conn:   conn,
		send:   make(chan Message, 256),
		done:   make(chan struct{}),
		UserID: userID,
		rooms:  make(map[string]struct{}),
	}
}

// JoinRoom adds the client to a room
func (c *Client) JoinRoom(roomID string) {
	c.rooms[roomID] = struct{}{}
}

// LeaveRoom removes the client from a room
func (c *Client) LeaveRoom(roomID string) {
	delete(c.rooms, roomID)
}

// IsInRoom checks if client is in a specific room
func (c *Client) IsInRoom(roomID string) bool {
	_, exists := c.rooms[roomID]
	return exists
}

func (c *Client) readPump(hub HubInterface) {
	defer func() {
		hub.UnregisterClient(c)
		c.conn.Close()
		close(c.done)
	}()
	c.conn.SetReadLimit(maxMessageSize)
	c.conn.SetReadDeadline(time.Now().Add(pongWait))
	c.conn.SetPongHandler(func(string) error { c.conn.SetReadDeadline(time.Now().Add(pongWait)); return nil })

	for {
		// First, read the raw JSON message
		_, messageBytes, err := c.conn.ReadMessage()
		if err != nil {
			if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseAbnormalClosure) {
				log.Printf("websocket error: %v", err)
			}
			log.Printf("Client %s disconnected: %v", c.UserID, err)
			return
		}

		// Try to parse as event-based format first
		var eventMessage map[string]interface{}
		if err := json.Unmarshal(messageBytes, &eventMessage); err != nil {
			log.Printf("Failed to parse message as JSON: %v", err)
			continue
		}

		var message Message

		// Check if this is the new event format
		if event, hasEvent := eventMessage["event"].(string); hasEvent {
			// New event-based format: { "event": "event_name", "data": {...} }
			message.Type = MessageType(event)

			// Extract data from the event
			if data, hasData := eventMessage["data"].(map[string]interface{}); hasData {
				// Convert the data map to Message fields
				if content, ok := data["content"].(string); ok {
					message.Content = content
				}
				if to, ok := data["to"].(string); ok {
					if toULID, err := ulid.Parse(to); err == nil {
						message.To = &toULID
					}
				}
				if chatType, ok := data["chatType"].(string); ok {
					message.ChatType = ChatType(chatType)
				}
				// if roomId, ok := data["roomId"].(string); ok {
				// 	message.RoomID = &roomId
				// }

				if chatId, ok := data["chatId"].(string); ok {
					ulid, err := ulid.Parse(chatId)
					if err == nil {
						message.ChatID = ulid
					}
				}

				// Handle read receipt specific data - store in Metadata for proper processing
				if message.Type == MessageTypeReadReceipt {
					var readReceipt ReadReceiptRequest
					if chatId, ok := data["chatId"].(string); ok {
						readReceipt.ChatID = chatId
					}
					if lastReadMessageId, ok := data["lastReadMessageId"].(string); ok {
						readReceipt.LastReadMessageID = lastReadMessageId
					}
					// Set the read receipt data in Metadata
					message.Metadata = readReceipt
				} else {
					// For other message types, handle chatId as roomId if roomId wasn't already set
					if chatId, ok := data["chatId"].(string); ok {
						// message.RoomID = &chatId
						ulid, err := ulid.Parse(chatId)
						if err == nil {
							message.ChatID = ulid
						}
					}
					if lastReadMessageId, ok := data["lastReadMessageId"].(string); ok {
						message.Content = lastReadMessageId
					}
				}

				// Handle file data if present
				if file, ok := data["file"].(map[string]interface{}); ok {
					message.File = &FileAttachment{
						FileUrl:  getStringFromMap(file, "fileUrl"),
						FileName: getStringFromMap(file, "fileName"),
						FileSize: getInt64FromMap(file, "fileSize"),
						MimeType: getStringFromMap(file, "mimeType"),
					}
				}
			}
		} else {
			// Old flat format - try to unmarshal directly to Message struct
			if err := json.Unmarshal(messageBytes, &message); err != nil {
				log.Printf("Failed to parse message: %v", err)
				continue
			}
		}

		// Set message metadata
		message.From = c.UserID
		message.Timestamp = time.Now()

		// Generate new ID for all messages
		messageID, _ := helpers.GenerateULID()
		message.ID = messageID

		// Handle the message through the hub
		hub.HandleMessage(message, c)
	}
}

// Helper functions for extracting values from map[string]interface{}
func getStringFromMap(m map[string]interface{}, key string) string {
	if val, ok := m[key].(string); ok {
		return val
	}
	return ""
}

func getInt64FromMap(m map[string]interface{}, key string) int64 {
	if val, ok := m[key].(float64); ok {
		return int64(val)
	}
	if val, ok := m[key].(int64); ok {
		return val
	}
	if val, ok := m[key].(int); ok {
		return int64(val)
	}
	return 0
}

func (c *Client) writePump() {
	ticker := time.NewTicker(pingPeriod)
	defer ticker.Stop()
	defer c.conn.Close()

	for {
		select {
		case message, ok := <-c.send:
			if !ok {
				// The send channel has been closed by the hub; attempt a graceful WebSocket close.
				c.conn.SetWriteDeadline(time.Now().Add(writeWait))
				_ = c.conn.WriteMessage(
					websocket.CloseMessage,
					websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""),
				)
				return
			}

			// Check if connection is still valid before sending message
			if c.conn == nil {
				log.Printf("writePump: connection is nil, cannot send message")
				return
			}

			c.conn.SetWriteDeadline(time.Now().Add(writeWait))

			eventMessage := map[string]any{
				"event": string(message.Type),
				"data":  message,
			}

			if err := c.conn.WriteJSON(eventMessage); err != nil {
				log.Printf("writePump error: %v", err)
				return
			}

		case <-ticker.C:
			c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if err := c.conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				log.Printf("writePump WriteMessage error: %v", err)
				return
			}

		case <-c.done:
			return
		}
	}
}

// func (c *Client) writePump() {
// 	ticker := time.NewTicker(pingPeriod)
// 	defer func() {
// 		ticker.Stop()
// 		c.conn.Close()
// 	}()

// 	for {
// 		select {
// 		case message, ok := <-c.send:
// 			if !ok {
// 				// The hub closed the channel, so we close the connection
// 				if c.conn != nil {
// 					c.conn.WriteMessage(websocket.CloseMessage, []byte{})
// 				}
// 				return
// 			}

// 			// Check if connection is still valid before sending message
// 			if c.conn == nil {
// 				log.Printf("writePump: connection is nil, cannot send message")
// 				return
// 			}

// 			c.conn.SetWriteDeadline(time.Now().Add(writeWait))

// 			// Wrap message in event format for frontend compatibility
// 			eventMessage := map[string]interface{}{
// 				"event": string(message.Type),
// 				"data":  message,
// 			}

// 			// Send JSON message in event format
// 			if err := c.conn.WriteJSON(eventMessage); err != nil {
// 				log.Printf("writePump error: %v", err)
// 				return
// 			}

// 		case <-ticker.C:
// 			// Check if connection is still valid before sending ping
// 			if c.conn == nil {
// 				log.Printf("writePump: connection is nil, stopping")
// 				return
// 			}

// 			c.conn.SetWriteDeadline(time.Now().Add(writeWait))
// 			if err := c.conn.WriteMessage(websocket.PingMessage, nil); err != nil {
// 				log.Printf("writePump ping error: %v", err)
// 				return
// 			}

// 		}
// 	}
// }
