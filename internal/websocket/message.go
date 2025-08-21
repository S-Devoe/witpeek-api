package ws

import (
	"time"

	"github.com/oklog/ulid"
)

type MessageType string

const (
	MessageTypeChat         MessageType = "chat"
	MessageTypeFile         MessageType = "file"   // New file message type
	MessageTypeTyping       MessageType = "typing" // Deprecated - use specific typing messages
	MessageTypeTypingStart  MessageType = "typing_start"
	MessageTypeTypingStop   MessageType = "typing_stop"
	MessageTypeJoin         MessageType = "join"
	MessageTypeLeave        MessageType = "leave"
	MessageTypeUserOnline   MessageType = "userOnline"
	MessageTypeUserOffline  MessageType = "userOffline"
	MessageTypeStatusUpdate MessageType = "status_update" // For read/delivered status
	MessageTypeMarkAsRead   MessageType = "mark_as_read"  // Explicitly mark messages as read in a chat
	MessageTypeChatFocus    MessageType = "chat_focus"    // User focuses on a specific chat
	MessageTypeChatBlur     MessageType = "chat_blur"     // User leaves/unfocuses a chat
	MessageTypeError        MessageType = "error"
	// Pagination message types
	MessageTypeGetMessages     MessageType = "get_messages"      // Request message history
	MessageTypeMessagesResult  MessageType = "messages_result"   // Response with message history
	MessageTypeGetFileMessages MessageType = "get_file_messages" // Request file message history
)

// Pagination constants
const (
	DefaultMessagePageSize = 25 // Default page size for message pagination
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
	ChatType  ChatType        `json:"chatType"`
	Content   string          `json:"content,omitempty"` // Text content (optional for file messages)
	File      *FileAttachment `json:"file,omitempty"`    // File attachment (for file messages)
	From      ulid.ULID       `json:"from"`
	To        *ulid.ULID      `json:"to,omitempty"`     // For personal chats
	RoomID    *string         `json:"roomId,omitempty"` // For group chats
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
	CreatedBy ulid.ULID              `json:"createdBy"`
	CreatedAt time.Time              `json:"createdAt"`
	UpdatedAt time.Time              `json:"updatedAt"`
}

// Pagination request structures

// GetMessagesRequest represents a request for paginated message history
type GetMessagesRequest struct {
	ChatID string `json:"chatId"`
	Cursor string `json:"cursor,omitempty"` // ULID cursor for pagination (empty for initial load)
	Limit  int32  `json:"limit,omitempty"`  // Number of messages to retrieve (defaults to DefaultMessagePageSize)
}

// MessagesResult represents the response for message history requests
type MessagesResult struct {
	Messages   []Message `json:"messages"`
	HasMore    bool      `json:"hasMore"`    // Whether there are more messages to load
	NextCursor string    `json:"nextCursor"` // Cursor for next page (empty if no more)
}

// GetFileMessagesRequest represents a request for paginated file message history
type GetFileMessagesRequest struct {
	ChatID string `json:"chatId"`
	Cursor string `json:"cursor,omitempty"` // ULID cursor for pagination
	Limit  int32  `json:"limit,omitempty"`  // Number of messages to retrieve
}

// PersonalChat represents a one-on-one chat
type PersonalChat struct {
	ID           string    `json:"id"`
	Participant1 ulid.ULID `json:"participant1"`
	Participant2 ulid.ULID `json:"participant2"`
	CreatedAt    time.Time `json:"createdAt"`
}
