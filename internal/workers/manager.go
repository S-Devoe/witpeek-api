package workers

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/witpeek/helpers"
	"github.com/witpeek/internal/deps"
)

// WorkerManager manages the worker pool and job processing
type WorkerManager struct {
	deps       *deps.Dependencies
	config     *Config
	pool       *WorkerPool
	processors map[JobType]JobProcessor
	mu         sync.RWMutex
	isRunning  bool
}

func NewWorkerManager(deps *deps.Dependencies, config *Config) *WorkerManager {
	if config == nil {
		config = DefaultConfig()
	}

	wm := &WorkerManager{
		deps:       deps,
		config:     config,
		processors: make(map[JobType]JobProcessor),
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

// Start starts the worker pool
func (wm *WorkerManager) Start(ctx context.Context) error {
	wm.mu.Lock()
	defer wm.mu.Unlock()

	if wm.isRunning {
		return fmt.Errorf("worker manager is already running")
	}

	// Create worker pool
	wm.pool = &WorkerPool{
		workers:     make([]Worker, 0, wm.config.WorkerCount),
		processors:  wm.processors,
		jobQueue:    make(chan *Job, wm.config.QueueSize),
		quit:        make(chan bool),
		workerCount: wm.config.WorkerCount,
	}

	// Start Redis stream consumer
	streamWorker := NewRedisStreamWorker(wm.deps, wm.config, wm.pool.jobQueue)
	wm.pool.workers = append(wm.pool.workers, streamWorker)

	// Start job workers
	for i := 0; i < wm.config.WorkerCount; i++ {
		worker := NewJobWorker(fmt.Sprintf("worker-%d", i), wm.pool.jobQueue, wm.processors)
		wm.pool.workers = append(wm.pool.workers, worker)
	}

	// Start all workers
	for _, worker := range wm.pool.workers {
		go func(w Worker) {
			if err := w.Start(ctx); err != nil {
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
		"queue_size":   fmt.Sprintf("%d", wm.config.QueueSize),
	})

	return nil
}

// Stop stops the worker pool
func (wm *WorkerManager) Stop() error {
	wm.mu.Lock()
	defer wm.mu.Unlock()

	if !wm.isRunning {
		return nil
	}

	// Signal workers to stop
	close(wm.pool.quit)

	// Stop all workers
	for _, worker := range wm.pool.workers {
		if err := worker.Stop(); err != nil {
			wm.deps.Logger.PrintError(err, map[string]string{
				"worker_id": worker.ID(),
				"action":    "stop_worker",
			})
		}
	}

	// Close job queue
	close(wm.pool.jobQueue)

	wm.isRunning = false
	wm.deps.Logger.PrintInfo("Worker manager stopped", nil)

	return nil
}

func (wm *WorkerManager) EnqueueJob(jobType JobType, payload map[string]interface{}) error {
	ulid, _ := helpers.GenerateULID()
	job := &Job{
		ID:         ulid.String(),
		Type:       jobType,
		Payload:    payload,
		Retries:    0,
		MaxRetries: wm.config.MaxRetries,
		CreatedAt:  time.Now(),
		ProcessAt:  time.Now(),
	}

	select {
	case wm.pool.jobQueue <- job:
		return nil
	default:
		return fmt.Errorf("job queue full, sent to retry stream")
	}

}

// RedisStreamWorker consumes Redis streams and converts to jobs
type RedisStreamWorker struct {
	id       string
	deps     *deps.Dependencies
	config   *Config
	jobQueue chan<- *Job
	quit     chan bool
}

// NewRedisStreamWorker creates a new Redis stream worker
func NewRedisStreamWorker(deps *deps.Dependencies, config *Config, jobQueue chan<- *Job) *RedisStreamWorker {
	return &RedisStreamWorker{
		id:       "redis-stream-worker",
		deps:     deps,
		config:   config,
		jobQueue: jobQueue,
		quit:     make(chan bool),
	}
}

// ID returns the worker ID
func (w *RedisStreamWorker) ID() string {
	return w.id
}

func (w *RedisStreamWorker) Start(ctx context.Context) error {
	client := w.deps.RedisClient.Client

	// --- Create consumer group if needed ---
	_, err := client.XGroupCreateMkStream(ctx,
		w.config.RedisStreamName,
		w.config.ConsumerGroup,
		"0").Result()

	if err != nil && !strings.Contains(err.Error(), "BUSYGROUP") {
		w.deps.Logger.PrintError(err, map[string]string{
			"action": "create_consumer_group",
			"stream": w.config.RedisStreamName,
			"group":  w.config.ConsumerGroup,
		})
	}

	w.deps.Logger.PrintInfo("Redis stream worker started", map[string]string{
		"stream":   w.config.RedisStreamName,
		"group":    w.config.ConsumerGroup,
		"consumer": w.config.ConsumerName,
	})

	// --- Recover pending messages first ---
	if err := w.recoverPending(ctx); err != nil {
		w.deps.Logger.PrintError(err, map[string]string{
			"action": "recover_pending",
		})
	}

	// --- Create retry consumer group if needed ---
	retryStream := fmt.Sprintf("%s:retry", w.config.RedisStreamName)
	_, err = client.XGroupCreateMkStream(ctx, retryStream, w.config.ConsumerGroup, "0").Result()
	if err != nil && !strings.Contains(err.Error(), "BUSYGROUP") {
		w.deps.Logger.PrintError(err, map[string]string{
			"action": "create_retry_consumer_group",
			"stream": retryStream,
			"group":  w.config.ConsumerGroup,
		})
	}

	// --- Start retry stream processor in its own goroutine ---
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			default:
				if err := w.processRetryStream(ctx); err != nil {
					w.deps.Logger.PrintError(err, map[string]string{
						"action": "process_retry_stream",
					})
					time.Sleep(time.Second)
				}
			}
		}
	}()

	for {
		select {
		case <-w.quit:
			w.deps.Logger.PrintInfo("Worker shutting down", nil)
			return nil
		case <-ctx.Done():
			return ctx.Err()
		default:
			streams, err := client.XReadGroup(ctx, &redis.XReadGroupArgs{
				Group:    w.config.ConsumerGroup,
				Consumer: w.config.ConsumerName,
				Streams:  []string{w.config.RedisStreamName, ">"},
				Block:    5 * time.Second,
				Count:    50,
			}).Result()

			if err != nil {
				if errors.Is(err, redis.Nil) {
					continue
				}
				w.deps.Logger.PrintError(err, map[string]string{"action": "read_stream"})
				time.Sleep(time.Second)
				continue
			}

			if len(streams) == 0 || len(streams[0].Messages) == 0 {
				continue
			}

			messages := streams[0].Messages

			// --- Group batchable messages (e.g. likes/unlikes) ---
			batchable := w.groupBatchableMessages(messages)

			if len(batchable) > 1 {
				if err := w.processBatchMessages(ctx, batchable); err != nil {
					w.deps.Logger.PrintError(err, map[string]string{
						"action": "process_batch_messages",
						"count":  fmt.Sprintf("%d", len(batchable)),
					})
				} else {
					for _, msg := range batchable {
						client.XAck(ctx, w.config.RedisStreamName, w.config.ConsumerGroup, msg.ID)
					}
				}
			}

			// --- Process remaining single messages ---
			for _, msg := range messages {
				if containsMessage(batchable, msg.ID) {
					continue
				}
				if err := w.processStreamMessage(ctx, msg); err != nil {
					w.deps.Logger.PrintError(err, map[string]string{
						"action":     "process_stream_message",
						"message_id": msg.ID,
					})
					// Dead letter
					_ = client.XAdd(ctx, &redis.XAddArgs{
						Stream: fmt.Sprintf("%s:dead", w.config.RedisStreamName),
						Values: map[string]interface{}{
							"orig_id": msg.ID,
							"error":   err.Error(),
						},
					})
					continue
				}
				client.XAck(ctx, w.config.RedisStreamName, w.config.ConsumerGroup, msg.ID)
			}
		}
	}
}

// --- Recover old pending messages ---
func (w *RedisStreamWorker) recoverPending(ctx context.Context) error {
	client := w.deps.RedisClient.Client

	pending, err := client.XPendingExt(ctx, &redis.XPendingExtArgs{
		Stream: w.config.RedisStreamName,
		Group:  w.config.ConsumerGroup,
		Start:  "-",
		End:    "+",
		Count:  50,
	}).Result()

	if err != nil && !errors.Is(err, redis.Nil) {
		return fmt.Errorf("failed to query pending messages: %w", err)
	}

	for _, p := range pending {
		// Claim messages idle for more than 60s
		if p.Idle < 60*time.Second {
			continue
		}
		claimed, err := client.XClaim(ctx, &redis.XClaimArgs{
			Stream:   w.config.RedisStreamName,
			Group:    w.config.ConsumerGroup,
			Consumer: w.config.ConsumerName,
			MinIdle:  60 * time.Second,
			Messages: []string{p.ID},
		}).Result()
		if err != nil {
			w.deps.Logger.PrintError(err, map[string]string{
				"action":     "xclaim_pending",
				"message_id": p.ID,
			})
			continue
		}
		for _, msg := range claimed {
			if err := w.processStreamMessage(ctx, msg); err != nil {
				w.deps.Logger.PrintError(err, map[string]string{
					"action":     "process_claimed_message",
					"message_id": msg.ID,
				})
				continue
			}
			client.XAck(ctx, w.config.RedisStreamName, w.config.ConsumerGroup, msg.ID)
		}
	}

	return nil
}

func containsMessage(messages []redis.XMessage, id string) bool {
	for _, m := range messages {
		if m.ID == id {
			return true
		}
	}
	return false
}

// Stop stops the worker
func (w *RedisStreamWorker) Stop() error {
	close(w.quit)
	return nil
}

// processStreamMessage converts Redis stream message to job
func (w *RedisStreamWorker) processStreamMessage(ctx context.Context, message redis.XMessage) error {
	eventType, ok := message.Values["type"].(string)
	if !ok {
		return fmt.Errorf("invalid event type in message %s", message.ID)
	}

	// Convert stream message to job
	ulid, _ := helpers.GenerateULID()
	job := &Job{
		ID:         ulid.String(),
		Type:       JobType(eventType),
		Payload:    message.Values,
		Retries:    0,
		MaxRetries: w.config.MaxRetries,
		CreatedAt:  time.Now(),
		ProcessAt:  time.Now(),
	}

	select {
	case w.jobQueue <- job:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	default:
		// Queue full, push to retry stream
		log.Print("job queue is full")
		retryStream := fmt.Sprintf("%s:retry", w.config.RedisStreamName)
		_, err := w.deps.RedisClient.Client.XAdd(ctx, &redis.XAddArgs{
			Stream: retryStream,
			Values: message.Values,
		}).Result()
		if err != nil {
			w.deps.Logger.PrintError(err, map[string]string{
				"action":     "push_to_retry_stream",
				"message_id": message.ID,
			})
		}
		return nil

	}
}

func (w *RedisStreamWorker) processRetryStream(ctx context.Context) error {
	retryStream := fmt.Sprintf("%s:retry", w.config.RedisStreamName)
	client := w.deps.RedisClient.Client

	streams, err := client.XReadGroup(ctx, &redis.XReadGroupArgs{
		Group:    w.config.ConsumerGroup,
		Consumer: w.config.ConsumerName,
		Streams:  []string{retryStream, ">"},
		Block:    50 * time.Second, // blocks efficiently
		Count:    50,
	}).Result()

	if err != nil {
		if errors.Is(err, redis.Nil) {
			return nil // nothing to do
		}
		return err
	}

	for _, msg := range streams[0].Messages {
		job := &Job{
			ID:         msg.ID,
			Type:       JobType(msg.Values["type"].(string)),
			Payload:    msg.Values,
			Retries:    0,
			MaxRetries: w.config.MaxRetries,
			CreatedAt:  time.Now(),
			ProcessAt:  time.Now(),
		}

		// Try to enqueue, wait if queue is full
	enqueueLoop:
		for {
			select {
			case w.jobQueue <- job:
				// Ack only after successful enqueue
				client.XAck(ctx, retryStream, w.config.ConsumerGroup, msg.ID)
				break enqueueLoop
			case <-ctx.Done():
				return ctx.Err()
			default:
				time.Sleep(100 * time.Millisecond)
			}
		}
	}

	return nil
}

// JobWorker processes jobs from the queue
type JobWorker struct {
	id         string
	jobQueue   <-chan *Job
	processors map[JobType]JobProcessor
	quit       chan bool
}

// NewJobWorker creates a new job worker
func NewJobWorker(id string, jobQueue <-chan *Job, processors map[JobType]JobProcessor) *JobWorker {
	return &JobWorker{
		id:         id,
		jobQueue:   jobQueue,
		processors: processors,
		quit:       make(chan bool),
	}
}

// ID returns the worker ID
func (w *JobWorker) ID() string {
	return w.id
}

// Start starts the job worker
func (w *JobWorker) Start(ctx context.Context) error {
	for {
		select {
		case job := <-w.jobQueue:
			if job == nil {
				return nil // Channel closed
			}
			w.processJob(ctx, job)
		case <-w.quit:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

func (w *JobWorker) Stop() error {
	close(w.quit)
	return nil
}

// processJob processes a single job
func (w *JobWorker) processJob(ctx context.Context, job *Job) {
	processor, exists := w.processors[job.Type]
	if !exists {
		log.Printf("No processor found for job type: %s", job.Type)
		return
	}

	if err := processor.Process(ctx, job); err != nil {
		job.Retries++
		if job.Retries < job.MaxRetries {
			// Retry with exponential backoff
			job.ProcessAt = time.Now().Add(time.Duration(job.Retries) * time.Second)
			log.Printf("Job %s failed, retrying (%d/%d): %v", job.ID, job.Retries, job.MaxRetries, err)
		} else {
			log.Printf("Job %s failed permanently after %d retries: %v", job.ID, job.Retries, err)
		}
	}
}

func (w *RedisStreamWorker) groupBatchableMessages(messages []redis.XMessage) []redis.XMessage {
	if len(messages) == 0 {
		return nil
	}

	maxBatchSize := w.config.BatchSize
	if maxBatchSize <= 0 {
		maxBatchSize = 50
	}

	var batchable []redis.XMessage
	type groupKey struct {
		action string
		postID string
	}
	groups := make(map[groupKey][]redis.XMessage)
	seen := make(map[string]bool)

	for _, msg := range messages {
		msgType, ok := msg.Values["type"].(string)
		if !ok || (msgType != "post_like" && msgType != "post_unlike") {
			continue
		}

		postID, _ := msg.Values["post"].(string)
		action, _ := msg.Values["action"].(string)
		key := groupKey{action, postID}
		groups[key] = append(groups[key], msg)
	}

	for k, msgs := range groups {
		if len(msgs) > maxBatchSize {
			msgs = msgs[:maxBatchSize]
		}
		for _, m := range msgs {
			if !seen[m.ID] {
				batchable = append(batchable, m)
				seen[m.ID] = true
			}
		}
		w.deps.Logger.PrintInfo("Grouped batchable messages", map[string]string{
			"action":  k.action,
			"post_id": k.postID,
			"count":   fmt.Sprintf("%d", len(msgs)),
		})
	}

	if len(batchable) > 1 {
		return batchable
	}
	return nil
}

func (w *RedisStreamWorker) processBatchMessages(ctx context.Context, messages []redis.XMessage) error {
	if len(messages) == 0 {
		return nil
	}

	var operations []any
	for _, msg := range messages {
		op := map[string]any{
			"job_type":  msg.Values["type"],
			"entity_id": msg.Values["post"],
			"user_id":   msg.Values["user"],
			"action":    msg.Values["action"],
			"delta":     msg.Values["delta"],
			"ts":        msg.Values["ts"],
		}
		operations = append(operations, op)
	}

	batchJob := &Job{
		ID:        fmt.Sprintf("batch_%d", time.Now().UnixNano()),
		Type:      JobTypeBatch,
		Payload:   map[string]any{"operations": operations},
		CreatedAt: time.Now(),
		ProcessAt: time.Now(),
	}

	select {
	case w.jobQueue <- batchJob:
		w.deps.Logger.PrintInfo("Dispatched batch job", map[string]string{
			"count": fmt.Sprintf("%d", len(messages)),
		})
		return nil
	case <-ctx.Done():
		return ctx.Err()
	default:
		return fmt.Errorf("job queue is full, cannot enqueue batch")
	}
}
