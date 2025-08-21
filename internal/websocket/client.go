package ws

import (
	"log"
	"time"

	"github.com/gofiber/contrib/websocket"
	"github.com/oklog/ulid"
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
	ID         ulid.ULID // Add client ID
	hub        *Hub
	conn       *websocket.Conn
	send       chan Message
	UserID     ulid.ULID
	rooms      map[string]struct{} // Track which rooms client is in
	activeChat string              // Track which chat user is currently viewing
}

// NewClient creates a new client
func NewClient(userID ulid.ULID, hub *Hub, conn *websocket.Conn) *Client {
	clientID, _ := ulid.New(ulid.Now(), nil)
	return &Client{
		ID:     clientID,
		hub:    hub,
		conn:   conn,
		send:   make(chan Message, 256),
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

func (c *Client) readPump(hub *Hub) {
	defer func() {
		hub.unregister <- c
		c.conn.Close()
	}()
	c.conn.SetReadLimit(maxMessageSize)
	c.conn.SetReadDeadline(time.Now().Add(pongWait))
	c.conn.SetPongHandler(func(string) error { c.conn.SetReadDeadline(time.Now().Add(pongWait)); return nil })

	for {
		var message Message
		err := c.conn.ReadJSON(&message)
		if err != nil {
			if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseAbnormalClosure) {
				log.Printf("websocket error: %v", err)
			}
			log.Printf("Client %s disconnected: %v", c.UserID, err)
			return
		}

		// Set message metadata
		message.From = c.UserID
		message.Timestamp = time.Now()
		messageID, _ := ulid.New(ulid.Now(), nil)
		message.ID = messageID

		// Handle the message through the hub
		hub.HandleMessage(message, c)
	}
}

func (c *Client) writePump() {
	ticker := time.NewTicker(pingPeriod)
	defer func() {
		ticker.Stop()
		c.conn.Close()
	}()

	for {
		select {
		case message, ok := <-c.send:
			if !ok {
				// The hub closed the channel, so we close the connection
				c.conn.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}

			c.conn.SetWriteDeadline(time.Now().Add(writeWait))

			// Send JSON message
			if err := c.conn.WriteJSON(message); err != nil {
				log.Printf("writePump error: %v", err)
				return
			}

		case <-ticker.C:
			c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if err := c.conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				log.Printf("writePump ping error: %v", err)
				return
			}
		}
	}
}
