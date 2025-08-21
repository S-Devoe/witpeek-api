package chats

import (
	"time"

	db "github.com/witpeek/internal/db/sqlc"
)

type ChatInfo struct {
	ID           string        `json:"id"`
	ChatType     string        `json:"chatType"`
	Name         string        `json:"name"`
	ImageUrl     string        `json:"imageUrl"`
	CreatedAt    time.Time     `json:"createdAt"`
	UpdatedAt    time.Time     `json:"updatedAt"`
	UnreadCount  interface{}   `json:"unreadCount"` // Can be int or "9+"
	UnreadRaw    int32         `json:"unreadRaw"`   // Raw unread count
	HasUnread    bool          `json:"hasUnread"`
	LastMessage  LastMessage   `json:"lastMessage,omitempty"`  // Optional last message
	Participants []Participant `json:"participants,omitempty"` // For personal chats
}

type LastMessage struct {
	ID          string       `json:"id"`
	Content     string       `json:"content"`
	SenderID    string       `json:"senderId"`
	SenderName  string       `json:"senderName"`
	MessageType db.NullMType `json:"messageType"`
	FileData    any          `json:"fileData,omitempty"` // Optional file data
	CreatedAt   time.Time    `json:"createdAt"`
}

type Participant struct {
	UserID   string `json:"userId"`
	Role     string `json:"role"`               // e.g., "member", "admin"
	Name     string `json:"name,omitempty"`     // Optional name
	ImageUrl string `json:"imageUrl,omitempty"` // Optional image URL
}
