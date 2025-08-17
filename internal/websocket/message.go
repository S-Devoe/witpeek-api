package ws

import (
	"time"

	"github.com/oklog/ulid"
)

type MessageType string

const (
	MessageTypeChat        MessageType = "chat"
	MessageTypeFile        MessageType = "file" // New file message type
	MessageTypeTyping      MessageType = "typing"
	MessageTypeJoin        MessageType = "join"
	MessageTypeLeave       MessageType = "leave"
	MessageTypeUserOnline  MessageType = "user_online"
	MessageTypeUserOffline MessageType = "user_offline"
	MessageTypeError       MessageType = "error"
)

type ChatType string

const (
	ChatTypePersonal ChatType = "personal"
	ChatTypeGroup    ChatType = "group"
)

// FileAttachment represents a file attachment in a message
type FileAttachment struct {
	URL      string `json:"url"`      // Cloudinary URL or file URL
	Filename string `json:"filename"` // Original filename
	Filesize int64  `json:"filesize"` // File size in bytes
	MimeType string `json:"mimetype"` // MIME type (e.g., "application/pdf", "image/jpeg")
}

// Message represents a chat message
type Message struct {
	ID        ulid.ULID       `json:"id"`
	Type      MessageType     `json:"type"`
	ChatType  ChatType        `json:"chat_type"`
	Content   string          `json:"content,omitempty"` // Text content (optional for file messages)
	File      *FileAttachment `json:"file,omitempty"`    // File attachment (for file messages)
	From      ulid.ULID       `json:"from"`
	To        *ulid.ULID      `json:"to,omitempty"`      // For personal chats
	RoomID    *string         `json:"room_id,omitempty"` // For group chats
	Timestamp time.Time       `json:"timestamp"`
	Metadata  interface{}     `json:"metadata,omitempty"` // For extra data like typing indicators
}

// Room represents a chat room for group chats
type Room struct {
	ID        string                 `json:"id"`
	Name      string                 `json:"name"`
	Type      ChatType               `json:"type"`
	Members   map[ulid.ULID]struct{} `json:"members"`
	Clients   map[*Client]struct{}   `json:"-"`
	CreatedBy ulid.ULID              `json:"created_by"`
	CreatedAt time.Time              `json:"created_at"`
	UpdatedAt time.Time              `json:"updated_at"`
}

// PersonalChat represents a one-on-one chat
type PersonalChat struct {
	ID           string    `json:"id"`
	Participant1 ulid.ULID `json:"participant1"`
	Participant2 ulid.ULID `json:"participant2"`
	CreatedAt    time.Time `json:"created_at"`
}
