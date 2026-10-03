package rabbitmq

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"sync"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
	"github.com/witpeek/config"
)

const (
	// Queue names for different entities
	QueueNamePosts         = "queue:posts:events"
	QueueNameComments      = "queue:comments:events"
	QueueNameUsers         = "queue:users:events"
	QueueNameGeneral       = "queue:general:events"
	QueueNameNotifications = "queue:notifications:events"

	// Dead letter queues
	QueueNamePostsDLQ         = "queue:posts:events:dlq"
	QueueNameCommentsDLQ      = "queue:comments:events:dlq"
	QueueNameUsersDLQ         = "queue:users:events:dlq"
	QueueNameGeneralDLQ       = "queue:general:events:dlq"
	QueueNameNotificationsDLQ = "queue:notifications:events:dlq"

	// Retry queues
	QueueNamePostsRetry         = "queue:posts:events:retry"
	QueueNameCommentsRetry      = "queue:comments:events:retry"
	QueueNameUsersRetry         = "queue:users:events:retry"
	QueueNameGeneralRetry       = "queue:general:events:retry"
	QueueNameNotificationsRetry = "queue:notifications:events:retry"

	// Exchange names
	ExchangeEvents = "events.direct"
	ExchangeDLX    = "events.dlx"
	ExchangeRetry  = "events.retry"

	// ExchangeWSBroadcast fans WebSocket messages out to every API instance.
	ExchangeWSBroadcast = "ws.broadcast"
)

// RabbitMQClient manages the RabbitMQ connection and channels
type RabbitMQClient struct {
	conn       *amqp.Connection
	channel    *amqp.Channel
	config     config.Config
	mu         sync.RWMutex
	isClosing  bool
	reconnectC chan struct{}
}

// Message represents a message to be published
type Message struct {
	Type      string                 `json:"type"`
	EntityID  string                 `json:"entity_id"`
	UserID    string                 `json:"user_id"`
	Timestamp int64                  `json:"timestamp"`
	Data      map[string]interface{} `json:"data,omitempty"`
}

// NewRabbitMQClient creates a new RabbitMQ client
func NewRabbitMQClient(cfg config.Config) (*RabbitMQClient, error) {
	client := &RabbitMQClient{
		config:     cfg,
		reconnectC: make(chan struct{}),
	}

	if err := client.connect(); err != nil {
		return nil, err
	}

	go client.handleReconnect()

	log.Println("RabbitMQ connected and queues initialized")
	return client, nil
}

// connect establishes the connection and sets up queues
func (r *RabbitMQClient) connect() error {
	r.mu.Lock()
	defer r.mu.Unlock()

	// Build connection URL
	connURL := r.config.RabbitMQURL
	if connURL == "" {
		connURL = fmt.Sprintf("amqp://%s:%s@%s:%d/",
			r.config.RabbitMQUser,
			r.config.RabbitMQPassword,
			r.config.RabbitMQHost,
			r.config.RabbitMQPort,
		)
	}

	var err error
	r.conn, err = amqp.Dial(connURL)
	if err != nil {
		return fmt.Errorf("failed to connect to RabbitMQ: %w", err)
	}

	r.channel, err = r.conn.Channel()
	if err != nil {
		r.conn.Close()
		return fmt.Errorf("failed to open channel: %w", err)
	}

	// Set QoS for fair dispatch
	if err := r.channel.Qos(10, 0, false); err != nil {
		return fmt.Errorf("failed to set QoS: %w", err)
	}

	// Setup exchanges
	if err := r.setupExchanges(); err != nil {
		return fmt.Errorf("failed to setup exchanges: %w", err)
	}

	// Setup all queues
	if err := r.setupQueues(); err != nil {
		return fmt.Errorf("failed to setup queues: %w", err)
	}

	return nil
}

// setupExchanges declares all necessary exchanges
func (r *RabbitMQClient) setupExchanges() error {
	exchanges := []string{ExchangeEvents, ExchangeDLX, ExchangeRetry}

	for _, exchange := range exchanges {
		err := r.channel.ExchangeDeclare(
			exchange, // name
			"direct", // type
			true,     // durable
			false,    // auto-deleted
			false,    // internal
			false,    // no-wait
			nil,      // arguments
		)
		if err != nil {
			return fmt.Errorf("failed to declare exchange %s: %w", exchange, err)
		}
	}

	// Declared here (not only by the subscriber) so publishing can never hit a
	// missing exchange, which would close the shared channel.
	if err := r.channel.ExchangeDeclare(ExchangeWSBroadcast, "fanout", true, false, false, false, nil); err != nil {
		return fmt.Errorf("failed to declare exchange %s: %w", ExchangeWSBroadcast, err)
	}

	return nil
}

// setupQueues declares all necessary queues with DLQ and retry support
func (r *RabbitMQClient) setupQueues() error {
	// Queue configurations: main queue -> DLQ queue -> retry queue
	queueConfigs := []struct {
		main  string
		dlq   string
		retry string
	}{
		{QueueNamePosts, QueueNamePostsDLQ, QueueNamePostsRetry},
		{QueueNameComments, QueueNameCommentsDLQ, QueueNameCommentsRetry},
		{QueueNameUsers, QueueNameUsersDLQ, QueueNameUsersRetry},
		{QueueNameGeneral, QueueNameGeneralDLQ, QueueNameGeneralRetry},
		{QueueNameNotifications, QueueNameNotificationsDLQ, QueueNameNotificationsRetry},
	}

	for _, qc := range queueConfigs {
		// Declare DLQ first
		_, err := r.channel.QueueDeclare(
			qc.dlq, // name
			true,   // durable
			false,  // delete when unused
			false,  // exclusive
			false,  // no-wait
			nil,    // arguments
		)
		if err != nil {
			return fmt.Errorf("failed to declare DLQ %s: %w", qc.dlq, err)
		}

		// Bind DLQ to DLX exchange
		err = r.channel.QueueBind(
			qc.dlq,      // queue name
			qc.main,     // routing key (same as main queue name)
			ExchangeDLX, // exchange
			false,       // no-wait
			nil,         // arguments
		)
		if err != nil {
			return fmt.Errorf("failed to bind DLQ %s: %w", qc.dlq, err)
		}

		// Declare retry queue with TTL that routes back to main queue
		_, err = r.channel.QueueDeclare(
			qc.retry, // name
			true,     // durable
			false,    // delete when unused
			false,    // exclusive
			false,    // no-wait
			amqp.Table{
				"x-dead-letter-exchange":    ExchangeEvents,
				"x-dead-letter-routing-key": qc.main,
				"x-message-ttl":             int32(30000), // 30 seconds retry delay
			},
		)
		if err != nil {
			return fmt.Errorf("failed to declare retry queue %s: %w", qc.retry, err)
		}

		// Bind retry queue to retry exchange
		err = r.channel.QueueBind(
			qc.retry,      // queue name
			qc.main,       // routing key
			ExchangeRetry, // exchange
			false,         // no-wait
			nil,           // arguments
		)
		if err != nil {
			return fmt.Errorf("failed to bind retry queue %s: %w", qc.retry, err)
		}

		// Declare main queue with DLX
		_, err = r.channel.QueueDeclare(
			qc.main, // name
			true,    // durable
			false,   // delete when unused
			false,   // exclusive
			false,   // no-wait
			amqp.Table{
				"x-dead-letter-exchange":    ExchangeDLX,
				"x-dead-letter-routing-key": qc.main,
			},
		)
		if err != nil {
			return fmt.Errorf("failed to declare queue %s: %w", qc.main, err)
		}

		// Bind main queue to events exchange
		err = r.channel.QueueBind(
			qc.main,        // queue name
			qc.main,        // routing key
			ExchangeEvents, // exchange
			false,          // no-wait
			nil,            // arguments
		)
		if err != nil {
			return fmt.Errorf("failed to bind queue %s: %w", qc.main, err)
		}
	}

	return nil
}

// handleReconnect re-establishes the connection whenever it drops, retrying
// with a capped backoff until it succeeds or the client is closed.
func (r *RabbitMQClient) handleReconnect() {
	for {
		r.mu.RLock()
		conn := r.conn
		r.mu.RUnlock()

		select {
		case err := <-conn.NotifyClose(make(chan *amqp.Error, 1)):
			r.mu.RLock()
			closing := r.isClosing
			r.mu.RUnlock()
			if closing {
				return
			}
			log.Printf("RabbitMQ connection lost: %v, attempting to reconnect...", err)
		case <-r.reconnectC:
			return
		}

		for attempt := 1; ; attempt++ {
			select {
			case <-r.reconnectC:
				return
			case <-time.After(min(time.Duration(attempt), 30) * time.Second):
			}
			if err := r.connect(); err != nil {
				log.Printf("Failed to reconnect to RabbitMQ (attempt %d): %v", attempt, err)
				continue
			}
			log.Println("RabbitMQ reconnected successfully")
			break
		}
	}
}

// Publish publishes a message to a queue
func (r *RabbitMQClient) Publish(ctx context.Context, queueName string, msg *Message) error {
	r.mu.RLock()
	defer r.mu.RUnlock()

	if r.channel == nil {
		return fmt.Errorf("channel is not initialized")
	}

	body, err := json.Marshal(msg)
	if err != nil {
		return fmt.Errorf("failed to marshal message: %w", err)
	}

	err = r.channel.PublishWithContext(
		ctx,
		ExchangeEvents, // exchange
		queueName,      // routing key
		false,          // mandatory
		false,          // immediate
		amqp.Publishing{
			DeliveryMode: amqp.Persistent,
			ContentType:  "application/json",
			Body:         body,
			Timestamp:    time.Now(),
		},
	)
	if err != nil {
		return fmt.Errorf("failed to publish message: %w", err)
	}

	return nil
}

// PublishRaw publishes raw data to a queue
func (r *RabbitMQClient) PublishRaw(ctx context.Context, queueName string, data map[string]any) error {
	r.mu.RLock()
	defer r.mu.RUnlock()

	if r.channel == nil {
		return fmt.Errorf("channel is not initialized")
	}

	body, err := json.Marshal(data)
	if err != nil {
		return fmt.Errorf("failed to marshal data: %w", err)
	}

	err = r.channel.PublishWithContext(
		ctx,
		ExchangeEvents, // exchange
		queueName,      // routing key
		false,          // mandatory
		false,          // immediate
		amqp.Publishing{
			DeliveryMode: amqp.Persistent,
			ContentType:  "application/json",
			Body:         body,
			Timestamp:    time.Now(),
		},
	)
	if err != nil {
		return fmt.Errorf("failed to publish data: %w", err)
	}

	return nil
}

// PublishToRetry publishes a message to the retry queue
func (r *RabbitMQClient) PublishToRetry(ctx context.Context, queueName string, data []byte) error {
	r.mu.RLock()
	defer r.mu.RUnlock()

	if r.channel == nil {
		return fmt.Errorf("channel is not initialized")
	}

	err := r.channel.PublishWithContext(
		ctx,
		ExchangeRetry, // exchange
		queueName,     // routing key (main queue name)
		false,         // mandatory
		false,         // immediate
		amqp.Publishing{
			DeliveryMode: amqp.Persistent,
			ContentType:  "application/json",
			Body:         data,
			Timestamp:    time.Now(),
		},
	)
	if err != nil {
		return fmt.Errorf("failed to publish to retry queue: %w", err)
	}

	return nil
}

// PublishToDLQ publishes a message to the dead letter queue
func (r *RabbitMQClient) PublishToDLQ(ctx context.Context, queueName string, data []byte, errorMsg string) error {
	r.mu.RLock()
	defer r.mu.RUnlock()

	if r.channel == nil {
		return fmt.Errorf("channel is not initialized")
	}

	err := r.channel.PublishWithContext(
		ctx,
		ExchangeDLX, // exchange
		queueName,   // routing key (main queue name)
		false,       // mandatory
		false,       // immediate
		amqp.Publishing{
			DeliveryMode: amqp.Persistent,
			ContentType:  "application/json",
			Body:         data,
			Timestamp:    time.Now(),
			Headers: amqp.Table{
				"x-error": errorMsg,
			},
		},
	)
	if err != nil {
		return fmt.Errorf("failed to publish to DLQ: %w", err)
	}

	return nil
}

// Consume starts consuming messages from a queue
// Each consumer gets its own channel to avoid concurrent channel access issues
func (r *RabbitMQClient) Consume(ctx context.Context, queueName, consumerTag string) (<-chan amqp.Delivery, error) {
	r.mu.RLock()
	conn := r.conn
	r.mu.RUnlock()

	if conn == nil {
		return nil, fmt.Errorf("connection is not initialized")
	}

	// Create a new channel for this consumer to avoid concurrent channel access
	ch, err := conn.Channel()
	if err != nil {
		return nil, fmt.Errorf("failed to create channel for consumer: %w", err)
	}

	// Set QoS for fair dispatch on this channel
	if err := ch.Qos(10, 0, false); err != nil {
		ch.Close()
		return nil, fmt.Errorf("failed to set QoS: %w", err)
	}

	msgs, err := ch.Consume(
		queueName,   // queue
		consumerTag, // consumer tag
		false,       // auto-ack (false for manual ack)
		false,       // exclusive
		false,       // no-local
		false,       // no-wait
		nil,         // args
	)
	if err != nil {
		ch.Close()
		return nil, fmt.Errorf("failed to register consumer: %w", err)
	}

	return msgs, nil
}

// GetChannel returns the channel for advanced operations
func (r *RabbitMQClient) GetChannel() *amqp.Channel {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.channel
}

// GetConnection returns the connection for creating new channels
func (r *RabbitMQClient) GetConnection() *amqp.Connection {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.conn
}

// Close closes the RabbitMQ connection
func (r *RabbitMQClient) Close() error {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.isClosing = true
	close(r.reconnectC)

	if r.channel != nil {
		if err := r.channel.Close(); err != nil {
			log.Printf("Error closing channel: %v", err)
		}
	}

	if r.conn != nil {
		if err := r.conn.Close(); err != nil {
			return fmt.Errorf("failed to close connection: %w", err)
		}
	}

	log.Println("RabbitMQ connection closed")
	return nil
}
