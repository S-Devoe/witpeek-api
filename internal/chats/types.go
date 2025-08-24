package chats

import (
	"time"

	db "github.com/witpeek/internal/db/sqlc"
)

// ChatInfo represents chat information with last message and participant details
type ChatInfo struct {
	ID           string        `json:"id" example:"01ARZ3NDEKTSV4RRFFQ69G5FAV"`
	ChatType     string        `json:"chatType" example:"personal"`
	Name         string        `json:"name" example:"John Doe"`
	ImageUrl     string        `json:"imageUrl" example:"https://example.com/avatar.jpg"`
	CreatedAt    time.Time     `json:"createdAt" example:"2023-01-01T00:00:00Z"`
	UpdatedAt    time.Time     `json:"updatedAt" example:"2023-01-01T00:00:00Z"`
	UnreadCount  interface{}   `json:"unreadCount" example:"5"` // Can be int or "9+"
	UnreadRaw    int32         `json:"unreadRaw" example:"5"`   // Raw unread count
	HasUnread    bool          `json:"hasUnread" example:"true"`
	LastMessage  LastMessage   `json:"lastMessage,omitempty"`  // Optional last message
	Participants []Participant `json:"participants,omitempty"` // For personal chats
}

// LastMessage represents the last message in a chat
type LastMessage struct {
	ID          string       `json:"id" example:"01ARZ3NDEKTSV4RRFFQ69G5FAV"`
	Content     string       `json:"content" example:"Hello, how are you?"`
	SenderID    string       `json:"senderId" example:"01ARZ3NDEKTSV4RRFFQ69G5FAV"`
	SenderName  string       `json:"senderName" example:"John Doe"`
	ImageUrl    *string      `json:"imageUrl,omitempty" example:"https://example.com/avatar.jpg"`
	MessageType db.NullMType `json:"messageType" example:"text"`
	FileData    any          `json:"fileData,omitempty"` // Optional file data
	CreatedAt   time.Time    `json:"createdAt" example:"2023-01-01T00:00:00Z"`
}

// Participant represents a chat participant
type Participant struct {
	UserID   string `json:"userId" example:"01ARZ3NDEKTSV4RRFFQ69G5FAV"`
	Role     string `json:"role" example:"member"`                                       // e.g., "member", "admin"
	Name     string `json:"name,omitempty" example:"John Doe"`                           // Optional name
	ImageUrl string `json:"imageUrl,omitempty" example:"https://example.com/avatar.jpg"` // Optional image URL
}
