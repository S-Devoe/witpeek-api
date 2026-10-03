package ws

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"time"

	"github.com/oklog/ulid/v2"
	amqp "github.com/rabbitmq/amqp091-go"
	"github.com/witpeek/infra/rabbitmq"
)

const (
	// RabbitMQ exchange and queue names for WebSocket broadcasts
	WSExchangeName = rabbitmq.ExchangeWSBroadcast
	WSQueuePrefix  = "ws.node."
)

// WSBroadcast represents a message to be broadcast via RabbitMQ
type WSBroadcast struct {
	Type     string  `json:"type"` // "user", "room", or "global"
	UserID   string  `json:"user_id,omitempty"`
	RoomID   string  `json:"room_id,omitempty"`
	Message  Message `json:"message"`
	ServerID string  `json:"server_id"` // ID of the server that sent this broadcast
}

// StartRabbitMQSubscriber consumes WebSocket broadcasts from other instances
// until ctx is cancelled, re-subscribing whenever the channel or connection drops.
func StartRabbitMQSubscriber(ctx context.Context, hub HubInterface, rabbitMQ *rabbitmq.RabbitMQClient, serverID string) {
	if rabbitMQ == nil {
		log.Printf("RabbitMQ client not available, WebSocket broadcast disabled")
		return
	}

	for {
		if err := consumeBroadcasts(ctx, hub, rabbitMQ, serverID); err != nil {
			log.Printf("WebSocket broadcast subscriber: %v", err)
		}

		select {
		case <-ctx.Done():
			log.Printf("RabbitMQ subscriber stopped (ServerID: %s)", serverID)
			return
		case <-time.After(2 * time.Second):
		}
	}
}

// consumeBroadcasts runs one subscription on a dedicated channel. It returns
// when ctx is cancelled or the channel closes.
func consumeBroadcasts(ctx context.Context, hub HubInterface, rabbitMQ *rabbitmq.RabbitMQClient, serverID string) error {
	conn := rabbitMQ.GetConnection()
	if conn == nil || conn.IsClosed() {
		return fmt.Errorf("RabbitMQ connection not available")
	}
	channel, err := conn.Channel()
	if err != nil {
		return fmt.Errorf("failed to open channel: %w", err)
	}
	defer channel.Close()

	// Exclusive, auto-delete queue unique to this server instance.
	q, err := channel.QueueDeclare(WSQueuePrefix+serverID, false, true, true, false, nil)
	if err != nil {
		return fmt.Errorf("failed to declare WebSocket queue: %w", err)
	}
	if err := channel.QueueBind(q.Name, "", WSExchangeName, false, nil); err != nil {
		return fmt.Errorf("failed to bind WebSocket queue: %w", err)
	}
	msgs, err := channel.Consume(q.Name, "ws-consumer-"+serverID, true, false, false, false, nil)
	if err != nil {
		return fmt.Errorf("failed to start WebSocket consumer: %w", err)
	}

	log.Printf("RabbitMQ subscriber started for WebSocket broadcasts (ServerID: %s)", serverID)

	for {
		select {
		case <-ctx.Done():
			return nil
		case msg, ok := <-msgs:
			if !ok {
				return fmt.Errorf("channel closed")
			}

			var broadcast WSBroadcast
			if err := json.Unmarshal(msg.Body, &broadcast); err != nil {
				log.Printf("Error unmarshaling RabbitMQ message: %v", err)
				continue
			}

			// Ignore messages from the same server to prevent duplication
			if broadcast.ServerID == serverID {
				continue
			}

			switch broadcast.Type {
			case "user":
				userID, err := ulid.Parse(broadcast.UserID)
				if err != nil {
					log.Printf("Invalid user ID in RabbitMQ broadcast: %v", err)
					continue
				}
				hub.SendToUser(userID, broadcast.Message)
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

// PublishWSToRabbitMQ publishes a WebSocket broadcast message to RabbitMQ
func PublishWSToRabbitMQ(ctx context.Context, rabbitMQ *rabbitmq.RabbitMQClient, wsb WSBroadcast) {
	if rabbitMQ == nil {
		return
	}

	channel := rabbitMQ.GetChannel()
	if channel == nil {
		log.Printf("RabbitMQ channel not available for WebSocket publish")
		return
	}

	data, err := json.Marshal(wsb)
	if err != nil {
		log.Printf("Error marshaling RabbitMQ broadcast: %v", err)
		return
	}

	err = channel.PublishWithContext(
		ctx,
		WSExchangeName, // exchange
		"",             // routing key (ignored for fanout)
		false,          // mandatory
		false,          // immediate
		amqp.Publishing{
			ContentType: "application/json",
			Body:        data,
		},
	)
	if err != nil {
		log.Printf("Error publishing to RabbitMQ: %v", err)
	}
}
