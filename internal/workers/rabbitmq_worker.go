package workers

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
	"github.com/witpeek/helpers"
	"github.com/witpeek/infra/rabbitmq"
	"github.com/witpeek/internal/deps"
)

// RabbitMQWorker consumes RabbitMQ queues and converts to jobs
type RabbitMQWorker struct {
	id             string
	deps           *deps.Dependencies
	config         *Config
	jobQueue       chan<- *Job
	quit           chan bool
	rabbitMQClient *rabbitmq.RabbitMQClient
}

// NewRabbitMQWorker creates a new RabbitMQ worker
func NewRabbitMQWorker(deps *deps.Dependencies, config *Config, jobQueue chan<- *Job) *RabbitMQWorker {
	return &RabbitMQWorker{
		id:             fmt.Sprintf("rabbitmq-worker-%s", config.RabbitMQQueueName),
		deps:           deps,
		config:         config,
		jobQueue:       jobQueue,
		quit:           make(chan bool),
		rabbitMQClient: deps.RabbitMQClient,
	}
}

// ID returns the worker ID
func (w *RabbitMQWorker) ID() string {
	return w.id
}

// Start starts consuming from the RabbitMQ queue
func (w *RabbitMQWorker) Start(ctx context.Context) error {
	if w.rabbitMQClient == nil {
		return fmt.Errorf("RabbitMQ client is not initialized")
	}

	consumerTag := fmt.Sprintf("consumer-%s-%d", w.config.RabbitMQQueueName, time.Now().UnixNano())

	w.deps.Logger.PrintInfo("RabbitMQ worker starting", map[string]string{
		"queue":    w.config.RabbitMQQueueName,
		"consumer": consumerTag,
	})

	// Start consuming from the queue
	msgs, err := w.rabbitMQClient.Consume(ctx, w.config.RabbitMQQueueName, consumerTag)
	if err != nil {
		return fmt.Errorf("failed to start consuming: %w", err)
	}

	w.deps.Logger.PrintInfo("RabbitMQ worker started", map[string]string{
		"queue":    w.config.RabbitMQQueueName,
		"consumer": consumerTag,
	})

	for {
		select {
		case <-w.quit:
			w.deps.Logger.PrintInfo("RabbitMQ worker shutting down", map[string]string{
				"queue": w.config.RabbitMQQueueName,
			})
			return nil
		case <-ctx.Done():
			return ctx.Err()
		case msg, ok := <-msgs:
			if !ok {
				// Channel closed, try to reconnect
				w.deps.Logger.PrintInfo("RabbitMQ channel closed, attempting to reconnect", map[string]string{
					"queue": w.config.RabbitMQQueueName,
				})
				time.Sleep(time.Second)

				msgs, err = w.rabbitMQClient.Consume(ctx, w.config.RabbitMQQueueName, consumerTag)
				if err != nil {
					w.deps.Logger.PrintError(fmt.Errorf("failed to reconnect: %w", err), map[string]string{
						"queue": w.config.RabbitMQQueueName,
					})
					time.Sleep(time.Second * 5)
				}
				continue
			}

			if err := w.processMessage(ctx, msg); err != nil {
				w.deps.Logger.PrintError(err, map[string]string{
					"action":     "process_rabbitmq_message",
					"message_id": msg.MessageId,
					"queue":      w.config.RabbitMQQueueName,
				})

				// Get retry count from headers
				retryCount := getRetryCount(msg)
				if retryCount < w.config.MaxRetries {
					// Send to retry queue
					if err := w.sendToRetry(ctx, msg, retryCount+1); err != nil {
						w.deps.Logger.PrintError(err, map[string]string{
							"action": "send_to_retry",
							"queue":  w.config.RabbitMQQueueName,
						})
					}
				} else {
					// Send to DLQ
					if err := w.sendToDLQ(ctx, msg, err.Error()); err != nil {
						w.deps.Logger.PrintError(err, map[string]string{
							"action": "send_to_dlq",
							"queue":  w.config.RabbitMQQueueName,
						})
					}
				}

				// Acknowledge the original message
				msg.Ack(false)
				continue
			}

			// Acknowledge successful processing
			msg.Ack(false)
		}
	}
}

// processMessage processes a single RabbitMQ message
func (w *RabbitMQWorker) processMessage(ctx context.Context, msg amqp.Delivery) error {
	// Parse the message body
	var payload map[string]interface{}
	if err := json.Unmarshal(msg.Body, &payload); err != nil {
		return fmt.Errorf("failed to unmarshal message: %w", err)
	}

	// Get the event type
	eventType, ok := payload["type"].(string)
	if !ok {
		return fmt.Errorf("invalid event type in message")
	}

	// Generate job ID
	ulid, _ := helpers.GenerateULID()

	// Create the job
	job := &Job{
		ID:         ulid.String(),
		Type:       JobType(eventType),
		Payload:    payload,
		Retries:    getRetryCount(msg),
		MaxRetries: w.config.MaxRetries,
		CreatedAt:  msg.Timestamp,
		ProcessAt:  time.Now(),
	}

	// Send to job queue
	select {
	case w.jobQueue <- job:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(5 * time.Second):
		return fmt.Errorf("timeout waiting to enqueue job")
	}
}

// sendToRetry sends a message to the retry queue
func (w *RabbitMQWorker) sendToRetry(ctx context.Context, msg amqp.Delivery, retryCount int) error {
	// Add retry count to headers
	headers := msg.Headers
	if headers == nil {
		headers = amqp.Table{}
	}
	headers["x-retry-count"] = int32(retryCount)

	// Create new message with updated headers
	channel := w.rabbitMQClient.GetChannel()
	if channel == nil {
		return fmt.Errorf("channel not available")
	}

	return channel.PublishWithContext(
		ctx,
		rabbitmq.ExchangeRetry,     // exchange
		w.config.RabbitMQQueueName, // routing key
		false,                      // mandatory
		false,                      // immediate
		amqp.Publishing{
			DeliveryMode: amqp.Persistent,
			ContentType:  msg.ContentType,
			Body:         msg.Body,
			Headers:      headers,
			Timestamp:    time.Now(),
		},
	)
}

// sendToDLQ sends a message to the dead letter queue
func (w *RabbitMQWorker) sendToDLQ(ctx context.Context, msg amqp.Delivery, errorMsg string) error {
	headers := msg.Headers
	if headers == nil {
		headers = amqp.Table{}
	}
	headers["x-error"] = errorMsg
	headers["x-original-queue"] = w.config.RabbitMQQueueName

	channel := w.rabbitMQClient.GetChannel()
	if channel == nil {
		return fmt.Errorf("channel not available")
	}

	return channel.PublishWithContext(
		ctx,
		rabbitmq.ExchangeDLX,       // exchange
		w.config.RabbitMQQueueName, // routing key
		false,                      // mandatory
		false,                      // immediate
		amqp.Publishing{
			DeliveryMode: amqp.Persistent,
			ContentType:  msg.ContentType,
			Body:         msg.Body,
			Headers:      headers,
			Timestamp:    time.Now(),
		},
	)
}

// Stop stops the worker
func (w *RabbitMQWorker) Stop() error {
	close(w.quit)
	return nil
}

// getRetryCount extracts the retry count from message headers
func getRetryCount(msg amqp.Delivery) int {
	if msg.Headers == nil {
		return 0
	}

	if count, ok := msg.Headers["x-retry-count"]; ok {
		switch v := count.(type) {
		case int32:
			return int(v)
		case int:
			return v
		case int64:
			return int(v)
		}
	}

	return 0
}

// PublishToQueue is a helper function to publish a job to a RabbitMQ queue
func PublishToQueue(ctx context.Context, client *rabbitmq.RabbitMQClient, queueName string, job *Job) error {
	if client == nil {
		return fmt.Errorf("RabbitMQ client is not initialized")
	}

	data := make(map[string]interface{})
	data["id"] = job.ID
	data["type"] = string(job.Type)
	for k, v := range job.Payload {
		data[k] = v
	}
	data["timestamp"] = time.Now().UnixMilli()

	return client.PublishRaw(ctx, queueName, data)
}

// BatchPublishToQueue publishes multiple jobs to a queue
func BatchPublishToQueue(ctx context.Context, client *rabbitmq.RabbitMQClient, queueName string, jobs []*Job) error {
	if client == nil {
		return fmt.Errorf("RabbitMQ client is not initialized")
	}

	for _, job := range jobs {
		if err := PublishToQueue(ctx, client, queueName, job); err != nil {
			log.Printf("Failed to publish job %s: %v", job.ID, err)
			// Continue with other jobs
		}
	}

	return nil
}
