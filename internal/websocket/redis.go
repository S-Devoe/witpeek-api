package ws

import (
	"context"
	"encoding/json"
	"log"

	"github.com/oklog/ulid"
	amqp "github.com/rabbitmq/amqp091-go"
	"github.com/witpeek/infra/rabbitmq"
)

const (
	// RabbitMQ exchange and queue names for WebSocket broadcasts
	WSExchangeName = "ws.broadcast"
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

// StartRabbitMQSubscriber starts a RabbitMQ consumer for WebSocket broadcasts
func StartRabbitMQSubscriber(ctx context.Context, hub HubInterface, rabbitMQ *rabbitmq.RabbitMQClient, serverID string) {
	if rabbitMQ == nil {
		log.Printf("RabbitMQ client not available, WebSocket broadcast disabled")
		return
	}

	channel := rabbitMQ.GetChannel()
	if channel == nil {
		log.Printf("RabbitMQ channel not available")
		return
	}

	// Declare fanout exchange for WebSocket broadcasts
	err := channel.ExchangeDeclare(
		WSExchangeName, // name
		"fanout",       // type - fanout sends to all bound queues
		true,           // durable
		false,          // auto-deleted
		false,          // internal
		false,          // no-wait
		nil,            // arguments
	)
	if err != nil {
		log.Printf("Failed to declare WebSocket exchange: %v", err)
		return
	}

	// Declare a unique queue for this server instance
	queueName := WSQueuePrefix + serverID
	q, err := channel.QueueDeclare(
		queueName, // name - unique per server
		false,     // durable
		true,      // delete when unused
		true,      // exclusive - only this connection can use it
		false,     // no-wait
		nil,       // arguments
	)
	if err != nil {
		log.Printf("Failed to declare WebSocket queue: %v", err)
		return
	}

	// Bind queue to exchange
	err = channel.QueueBind(
		q.Name,         // queue name
		"",             // routing key (ignored for fanout)
		WSExchangeName, // exchange
		false,          // no-wait
		nil,            // arguments
	)
	if err != nil {
		log.Printf("Failed to bind WebSocket queue: %v", err)
		return
	}

	// Start consuming
	msgs, err := channel.Consume(
		q.Name,                  // queue
		"ws-consumer-"+serverID, // consumer tag
		true,                    // auto-ack
		false,                   // exclusive
		false,                   // no-local
		false,                   // no-wait
		nil,                     // args
	)
	if err != nil {
		log.Printf("Failed to start WebSocket consumer: %v", err)
		return
	}

	log.Printf("RabbitMQ subscriber started for WebSocket broadcasts (ServerID: %s)", serverID)

	for {
		select {
		case <-ctx.Done():
			log.Printf("RabbitMQ subscriber stopped (ServerID: %s)", serverID)
			return
		case msg, ok := <-msgs:
			if !ok {
				log.Printf("RabbitMQ subscriber channel closed (ServerID: %s)", serverID)
				return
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

			log.Printf("DEBUG: Processing RabbitMQ message from server %s (current: %s)", broadcast.ServerID, serverID)

			// Route the message based on type
			switch broadcast.Type {
			case "user":
				if broadcast.UserID != "" {
					userID, err := ulid.Parse(broadcast.UserID)
					if err != nil {
						log.Printf("Invalid user ID in RabbitMQ broadcast: %v", err)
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

// PublishWS publishes a WebSocket broadcast message to RabbitMQ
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
