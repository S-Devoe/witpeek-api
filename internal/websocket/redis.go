package ws

import (
	"context"
	"encoding/json"
	"log"

	"github.com/oklog/ulid"
	"github.com/redis/go-redis/v9"
)

const RedisChannel = "ws.broadcast"

var ctx = context.Background()

// WSBroadcast represents a message to be broadcast via Redis
type WSBroadcast struct {
	Type     string  `json:"type"` // "user", "room", or "global"
	UserID   string  `json:"user_id,omitempty"`
	RoomID   string  `json:"room_id,omitempty"`
	Message  Message `json:"message"`
	ServerID string  `json:"server_id"` // ID of the server that sent this broadcast
}

func StartRedisSubscriber(ctx context.Context, hub HubInterface, rdb *redis.Client, serverID string) {
	pubsub := rdb.Subscribe(ctx, RedisChannel)
	defer pubsub.Close()

	log.Printf("Redis subscriber started for WebSocket broadcasts (ServerID: %s)", serverID)

	// Listen for messages
	ch := pubsub.Channel()
	for {
		select {
		case <-ctx.Done():
			log.Printf("Redis subscriber stopped (ServerID: %s)", serverID)
			return
		case msg, ok := <-ch:
			if !ok {
				log.Printf("Redis subscriber channel closed (ServerID: %s)", serverID)
				return
			}
			if msg == nil {
				continue
			}

			var broadcast WSBroadcast
			if err := json.Unmarshal([]byte(msg.Payload), &broadcast); err != nil {
				log.Printf("Error unmarshaling Redis message: %v", err)
				continue
			}

			// Ignore messages from the same server to prevent duplication
			if broadcast.ServerID == serverID {
				continue
			}

			log.Printf("DEBUG: Processing Redis message from server %s (current: %s)", broadcast.ServerID, serverID)

			// Route the message based on type
			switch broadcast.Type {
			case "user":
				if broadcast.UserID != "" {
					userID, err := ulid.Parse(broadcast.UserID)
					if err != nil {
						log.Printf("Invalid user ID in Redis broadcast: %v", err)
						continue
					}
					hub.SendToUser(userID, broadcast.Message)
				}
			case "room":
				if broadcast.RoomID != "" {
					hub.SendToRoom(broadcast.RoomID, broadcast.Message)
				}
			case "global":
				hub.BroadcastToAll(broadcast.Message)
			default:
				log.Printf("Unknown broadcast type: %s", broadcast.Type)
			}
		}
	}
}

func PublishWS(rdb *redis.Client, wsb WSBroadcast) {
	data, err := json.Marshal(wsb)
	if err != nil {
		log.Printf("Error marshaling Redis broadcast: %v", err)
		return
	}

	err = rdb.Publish(ctx, RedisChannel, data).Err()
	if err != nil {
		log.Printf("Error publishing to Redis: %v", err)
	}
}
