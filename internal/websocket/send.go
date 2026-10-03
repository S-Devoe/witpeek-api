package ws

import (
	"context"

	"github.com/oklog/ulid/v2"
)

// SendToUserDistributed sends a message to a user locally and via RabbitMQ
func (s *WSServer) SendToUserDistributed(userID ulid.ULID, message Message) {
	// Enrich message with sender information before sending
	s.enrichMessageWithSenderInfo(&message)

	// Send locally first
	s.Hub.SendToUser(userID, message)

	// Publish to RabbitMQ for other servers (with server ID to prevent echo)
	if s.Deps.RabbitMQClient != nil {
		broadcast := WSBroadcast{
			Type:     "user",
			UserID:   userID.String(),
			Message:  message,
			ServerID: s.ServerID,
		}
		PublishWSToRabbitMQ(context.Background(), s.Deps.RabbitMQClient, broadcast)
	}
}

// SendToRoomDistributed sends a message to a room locally and via RabbitMQ
func (s *WSServer) SendToRoomDistributed(roomID string, message Message) {

	// Send locally first
	s.Hub.SendToRoom(roomID, message)

	// Publish to RabbitMQ for other servers (with server ID to prevent echo)
	if s.Deps.RabbitMQClient != nil {
		broadcast := WSBroadcast{
			Type:     "room",
			RoomID:   roomID,
			Message:  message,
			ServerID: s.ServerID,
		}
		PublishWSToRabbitMQ(context.Background(), s.Deps.RabbitMQClient, broadcast)
	}
}

// BroadcastToAllDistributed broadcasts a message to all clients locally and via RabbitMQ
func (s *WSServer) BroadcastToAllDistributed(message Message) {
	// Send locally first
	s.Hub.BroadcastToAll(message)

	// Publish to RabbitMQ for other servers (with server ID to prevent echo)
	if s.Deps.RabbitMQClient != nil {
		broadcast := WSBroadcast{
			Type:     "global",
			Message:  message,
			ServerID: s.ServerID,
		}
		PublishWSToRabbitMQ(context.Background(), s.Deps.RabbitMQClient, broadcast)
	}
}

// CreateRoom creates a new group chat room
func (s *WSServer) CreateRoom(roomID, name string, createdBy ulid.ULID, members []ulid.ULID) *Room {
	return s.Hub.CreateRoom(roomID, name, createdBy, members)
}

// JoinRoom adds a user to a room
func (s *WSServer) JoinRoom(roomID string, userID ulid.ULID) error {
	return s.Hub.JoinRoom(roomID, userID)
}

// LeaveRoom removes a user from a room
func (s *WSServer) LeaveRoom(roomID string, userID ulid.ULID) error {
	return s.Hub.LeaveRoom(roomID, userID)
}
