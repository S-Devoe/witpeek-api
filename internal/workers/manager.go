package workers

import (
	"context"
	"fmt"
	"log"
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

// EnqueueJob adds a job to the queue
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
		return fmt.Errorf("job queue is full")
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

// Start starts the Redis stream worker
func (w *RedisStreamWorker) Start(ctx context.Context) error {
	// Create consumer group if it doesn't exist, using MKSTREAM to create the stream if needed
	_, err := w.deps.RedisClient.Client.XGroupCreateMkStream(ctx, w.config.RedisStreamName, w.config.ConsumerGroup, "0").Result()
	if err != nil && err.Error() != "BUSYGROUP Consumer Group name already exists" {
		w.deps.Logger.PrintError(err, map[string]string{
			"action": "create_consumer_group",
			"stream": w.config.RedisStreamName,
			"group":  w.config.ConsumerGroup,
		})
	}

	for {
		select {
		case <-w.quit:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		default:
			// Read from Redis stream using new generic method
			messages, err := w.deps.RedisClient.ReadStream(ctx, w.config.RedisStreamName, w.config.ConsumerGroup, w.config.ConsumerName, 10, time.Second)

			if err != nil {
				if err != redis.Nil {
					w.deps.Logger.PrintError(err, map[string]string{
						"action": "read_stream",
						"stream": w.config.RedisStreamName,
					})
				}
				continue
			}

			// Process messages
			for _, message := range messages {
				if err := w.processStreamMessage(ctx, message); err != nil {
					w.deps.Logger.PrintError(err, map[string]string{
						"action":     "process_stream_message",
						"message_id": message.ID,
					})
				} else {
					// Acknowledge message using new generic method
					w.deps.RedisClient.AckMessage(ctx, w.config.RedisStreamName, w.config.ConsumerGroup, message.ID)
				}
			}

			batchableMessages := w.groupBatchableMessages(messages)

			if len(batchableMessages) > 1 {
				// Process as batch
				if err := w.processBatchMessages(ctx, batchableMessages); err != nil {
					w.deps.Logger.PrintError(err, map[string]string{
						"action": "process_batch_messages",
						"count":  fmt.Sprintf("%d", len(batchableMessages)),
					})
				} else {
					// Acknowledge all batch messages
					for _, message := range batchableMessages {
						w.deps.RedisClient.AckMessage(ctx, w.config.RedisStreamName, w.config.ConsumerGroup, message.ID)
					}
				}
			} else {
				// Process individual messages
				// ...existing code...
			}
		}
	}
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
		return fmt.Errorf("job queue is full")
	}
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
			log.Printf("failed job payload: %+v", job.Payload)
		} else {
			log.Printf("Job %s failed permanently after %d retries: %v", job.ID, job.Retries, err)
		}
	}
}

// groupBatchableMessages groups messages that can be processed together
func (w *RedisStreamWorker) groupBatchableMessages(messages []redis.XMessage) []redis.XMessage {
	// For now, group like/unlike operations that can be batched
	var batchable []redis.XMessage

	for _, message := range messages {
		messageType, exists := message.Values["type"].(string)
		if !exists {
			continue
		}

		// Only batch like/unlike operations
		if messageType == "post_like" || messageType == "post_unlike" {
			batchable = append(batchable, message)
		}
	}

	// Only return batch if we have multiple operations
	if len(batchable) > 1 {
		return batchable
	}

	return nil
}

// processBatchMessages processes multiple messages as a batch operation
func (w *RedisStreamWorker) processBatchMessages(ctx context.Context, messages []redis.XMessage) error {
	if len(messages) == 0 {
		return nil
	}

	// Convert messages to batch operations
	var operations []interface{}

	for _, message := range messages {
		op := map[string]interface{}{
			"job_type":  message.Values["type"],
			"entity_id": message.Values["post"],
			"user_id":   message.Values["user"],
			"action":    message.Values["action"],
			"delta":     message.Values["delta"],
			"ts":        message.Values["ts"],
		}
		operations = append(operations, op)
	}

	// Create batch job
	batchJob := &Job{
		ID:       fmt.Sprintf("batch_%d", time.Now().UnixNano()),
		Type:     JobTypeBatch,
		Priority: PriorityNormal,
		Payload: map[string]interface{}{
			"operations": operations,
		},
		CreatedAt: time.Now(),
	}

	// Send batch job to job queue for processing
	select {
	case w.jobQueue <- batchJob:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	default:
		return fmt.Errorf("job queue is full, cannot process batch")
	}
}
