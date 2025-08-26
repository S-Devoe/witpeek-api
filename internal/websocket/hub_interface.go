package ws

import (
	"github.com/oklog/ulid"
)

// HubInterface defines the common interface for both Hub and ScalableHub
type HubInterface interface {
	// Core operations
	Run()
	Stop()

	// Client management
	RegisterClient(client *Client)
	UnregisterClient(client *Client)

	// Message operations
	HandleMessage(message Message, sender *Client)
	SendToUser(userID ulid.ULID, message Message)
	SendToRoom(roomID string, message Message)
	BroadcastToAll(message Message)

	// User status operations
	IsUserOnline(userID ulid.ULID) bool
	GetOnlineUsers() []ulid.ULID
	GetUserConnectionCount(userID ulid.ULID) int
	GetOnlineUserCount() int
	GetTotalConnectionCount() int
	IsUserActivelyViewingChat(userID ulid.ULID, chatID string) bool

	// Room management operations
	CreateRoom(roomID, name string, createdBy ulid.ULID, members []ulid.ULID) *Room
	JoinRoom(roomID string, userID ulid.ULID) error
	LeaveRoom(roomID string, userID ulid.ULID) error
	GetRoom(roomID string) (*Room, bool)
	AddClientToRoom(client *Client, roomID string)
	RemoveClientFromRoom(client *Client, roomID string)

	// Server reference
	SetWSServer(server *WSServer)
}

// Ensure both Hub and ScalableHub implement the interface
var _ HubInterface = (*Hub)(nil)
var _ HubInterface = (*ScalableHub)(nil)
