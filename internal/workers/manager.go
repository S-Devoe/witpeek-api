package workers

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"sync"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
	"github.com/witpeek/helpers"
	"github.com/witpeek/infra/rabbitmq"
	"github.com/witpeek/internal/deps"
)

// WorkerManager manages the worker pool and job processing
type WorkerManager struct {
	deps       *deps.Dependencies
	config     *Config
	processors map[JobType]JobProcessor
	workers    []*DirectRabbitMQWorker
	mu         sync.RWMutex
	isRunning  bool
	ctx        context.Context
	cancel     context.CancelFunc
}

func NewWorkerManager(deps *deps.Dependencies, config *Config) *WorkerManager {
	if config == nil {
		config = DefaultConfig()
	}

	wm := &WorkerManager{
		deps:       deps,
		config:     config,
		processors: make(map[JobType]JobProcessor),
		workers:    make([]*DirectRabbitMQWorker, 0),
	}

	// Register default processors
	wm.RegisterProcessor(NewLikeProcessor(deps))
	wm.RegisterProcessor(NewViewProcessor(deps))
	wm.RegisterProcessor(NewBatchProcessor(deps, config))
	wm.RegisterProcessor(NewCreateCommentProcessor(deps))
	wm.RegisterProcessor(NewCommentLikeProcessor(deps))

	return wm
}

// RegisterProcessor registers a job processor
func (wm *WorkerManager) RegisterProcessor(processor JobProcessor) {
	wm.mu.Lock()
	defer wm.mu.Unlock()
	wm.processors[processor.JobType()] = processor
}

// Start starts the worker pool - each worker consumes directly from RabbitMQ
func (wm *WorkerManager) Start(ctx context.Context) error {
	wm.mu.Lock()
	defer wm.mu.Unlock()

	if wm.isRunning {
		return fmt.Errorf("worker manager is already running")
	}

	if wm.deps.RabbitMQClient == nil {
		return fmt.Errorf("RabbitMQ client is required but not initialized")
	}

	wm.ctx, wm.cancel = context.WithCancel(ctx)

	// Create workers that consume directly from RabbitMQ
	for i := 0; i < wm.config.WorkerCount; i++ {
		worker := NewDirectRabbitMQWorker(
			fmt.Sprintf("worker-%d", i),
			wm.deps,
			wm.config,
			wm.processors,
		)
		wm.workers = append(wm.workers, worker)

		go func(w *DirectRabbitMQWorker) {
			if err := w.Start(wm.ctx); err != nil {
				wm.deps.Logger.PrintError(err, map[string]string{
					"worker_id": w.ID(),
					"action":    "start_worker",
				})
			}
		}(worker)
	}

	wm.isRunning = true
	wm.deps.Logger.PrintInfo("Worker manager started", map[string]string{
		"worker_count": fmt.Sprintf("%d", wm.config.WorkerCount),
		"queue":        wm.config.RabbitMQQueueName,
	})

	return nil
}

// Stop stops all workers
func (wm *WorkerManager) Stop() error {
	wm.mu.Lock()
	defer wm.mu.Unlock()

	if !wm.isRunning {
		return nil
	}

	// Cancel context to signal all workers to stop
	if wm.cancel != nil {
		wm.cancel()
	}

	// Stop all workers
	for _, worker := range wm.workers {
		if err := worker.Stop(); err != nil {
			wm.deps.Logger.PrintError(err, map[string]string{
				"worker_id": worker.ID(),
				"action":    "stop_worker",
			})
		}
	}

	wm.isRunning = false
	wm.deps.Logger.PrintInfo("Worker manager stopped", nil)

	return nil
}

// EnqueueJob publishes a job directly to RabbitMQ
func (wm *WorkerManager) EnqueueJob(jobType JobType, payload map[string]interface{}) error {
	if wm.deps.RabbitMQClient == nil {
		return fmt.Errorf("RabbitMQ client not available")
	}

	payload["type"] = string(jobType)

	return wm.deps.RabbitMQClient.PublishRaw(context.Background(), wm.config.RabbitMQQueueName, payload)
}

// DirectRabbitMQWorker consumes directly from RabbitMQ and processes jobs
type DirectRabbitMQWorker struct {
	id         string
	deps       *deps.Dependencies
	config     *Config
	processors map[JobType]JobProcessor
	channel    *amqp.Channel
	quit       chan struct{}
	mu         sync.Mutex
}

func NewDirectRabbitMQWorker(id string, deps *deps.Dependencies, config *Config, processors map[JobType]JobProcessor) *DirectRabbitMQWorker {
	return &DirectRabbitMQWorker{
		id:         id,
		deps:       deps,
		config:     config,
		processors: processors,
		quit:       make(chan struct{}),
	}
}

func (w *DirectRabbitMQWorker) ID() string {
	return w.id
}

// Start consumes from RabbitMQ until ctx is cancelled or Stop is called. If the
// channel or connection drops, it keeps retrying so the worker survives broker
// restarts.
func (w *DirectRabbitMQWorker) Start(ctx context.Context) error {
	for {
		err := w.consume(ctx)

		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-w.quit:
			return nil
		default:
		}

		fields := map[string]string{"worker_id": w.id}
		if err != nil {
			w.deps.Logger.PrintError(err, fields)
		} else {
			w.deps.Logger.PrintInfo("Channel closed, attempting to reconnect", fields)
		}

		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-w.quit:
			return nil
		case <-time.After(2 * time.Second):
		}
	}
}

// consume runs a single consume session. It returns nil when the delivery
// channel closes and an error if the session could not be set up.
func (w *DirectRabbitMQWorker) consume(ctx context.Context) error {
	conn := w.deps.RabbitMQClient.GetConnection()
	if conn == nil || conn.IsClosed() {
		return fmt.Errorf("RabbitMQ connection not available")
	}

	channel, err := conn.Channel()
	if err != nil {
		return fmt.Errorf("failed to create channel: %w", err)
	}
	w.mu.Lock()
	w.channel = channel
	w.mu.Unlock()

	// Prefetch 1 message at a time per worker
	if err := channel.Qos(1, 0, false); err != nil {
		channel.Close()
		return fmt.Errorf("failed to set QoS: %w", err)
	}

	consumerTag := fmt.Sprintf("%s-%s-%d", w.config.RabbitMQQueueName, w.id, time.Now().UnixNano())

	msgs, err := channel.Consume(
		w.config.RabbitMQQueueName,
		consumerTag,
		false, // auto-ack = false (manual ack)
		false, // exclusive
		false, // no-local
		false, // no-wait
		nil,
	)
	if err != nil {
		channel.Close()
		return fmt.Errorf("failed to start consuming: %w", err)
	}

	w.deps.Logger.PrintInfo("Worker started consuming", map[string]string{
		"worker_id": w.id,
		"queue":     w.config.RabbitMQQueueName,
		"consumer":  consumerTag,
	})

	for {
		select {
		case <-ctx.Done():
			return nil
		case <-w.quit:
			return nil
		case msg, ok := <-msgs:
			if !ok {
				return nil
			}

			if err := w.processMessage(ctx, msg); err != nil {
				w.handleFailure(ctx, channel, msg, err)
			} else {
				msg.Ack(false)
			}
		}
	}
}

func (w *DirectRabbitMQWorker) processMessage(ctx context.Context, msg amqp.Delivery) error {
	var payload map[string]interface{}
	if err := json.Unmarshal(msg.Body, &payload); err != nil {
		return fmt.Errorf("failed to unmarshal message: %w", err)
	}

	eventType, ok := payload["type"].(string)
	if !ok {
		return fmt.Errorf("invalid event type in message")
	}

	processor, exists := w.processors[JobType(eventType)]
	if !exists {
		log.Printf("[%s] No processor found for job type: %s", w.id, eventType)
		return nil // Don't retry if no processor
	}

	ulid, _ := helpers.GenerateULID()
	job := &Job{
		ID:         ulid.String(),
		Type:       JobType(eventType),
		Payload:    payload,
		Retries:    getRetryCount(msg),
		MaxRetries: w.config.MaxRetries,
		CreatedAt:  msg.Timestamp,
		ProcessAt:  time.Now(),
	}

	return processor.Process(ctx, job)
}

func (w *DirectRabbitMQWorker) handleFailure(ctx context.Context, channel *amqp.Channel, msg amqp.Delivery, err error) {
	retryCount := getRetryCount(msg)

	w.deps.Logger.PrintError(err, map[string]string{
		"worker_id":   w.id,
		"retry_count": fmt.Sprintf("%d/%d", retryCount+1, w.config.MaxRetries),
		"queue":       w.config.RabbitMQQueueName,
	})

	if retryCount < w.config.MaxRetries {
		// Send to retry queue (has TTL, will return to main queue)
		if err := w.sendToRetry(ctx, channel, msg, retryCount+1); err != nil {
			w.deps.Logger.PrintError(err, map[string]string{
				"action":    "send_to_retry",
				"worker_id": w.id,
			})
		}
	} else {
		// Send to DLQ after max retries
		if err := w.sendToDLQ(ctx, channel, msg, err.Error()); err != nil {
			w.deps.Logger.PrintError(err, map[string]string{
				"action":    "send_to_dlq",
				"worker_id": w.id,
			})
		}
		log.Printf("[%s] Job failed permanently after %d retries", w.id, w.config.MaxRetries)
	}

	// Acknowledge original message (it's been moved to retry/DLQ)
	msg.Ack(false)
}

func (w *DirectRabbitMQWorker) sendToRetry(ctx context.Context, channel *amqp.Channel, msg amqp.Delivery, retryCount int) error {
	headers := msg.Headers
	if headers == nil {
		headers = amqp.Table{}
	}
	headers["x-retry-count"] = int32(retryCount)

	return channel.PublishWithContext(
		ctx,
		rabbitmq.ExchangeRetry,
		w.config.RabbitMQQueueName,
		false,
		false,
		amqp.Publishing{
			DeliveryMode: amqp.Persistent,
			ContentType:  "application/json",
			Body:         msg.Body,
			Headers:      headers,
			Timestamp:    time.Now(),
		},
	)
}

func (w *DirectRabbitMQWorker) sendToDLQ(ctx context.Context, channel *amqp.Channel, msg amqp.Delivery, errorMsg string) error {
	headers := msg.Headers
	if headers == nil {
		headers = amqp.Table{}
	}
	headers["x-error"] = errorMsg
	headers["x-original-queue"] = w.config.RabbitMQQueueName

	return channel.PublishWithContext(
		ctx,
		rabbitmq.ExchangeDLX,
		w.config.RabbitMQQueueName,
		false,
		false,
		amqp.Publishing{
			DeliveryMode: amqp.Persistent,
			ContentType:  "application/json",
			Body:         msg.Body,
			Headers:      headers,
			Timestamp:    time.Now(),
		},
	)
}

func (w *DirectRabbitMQWorker) Stop() error {
	close(w.quit)
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.channel != nil && !w.channel.IsClosed() {
		return w.channel.Close()
	}
	return nil
}

// getRetryCount extracts retry count from message headers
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
