package workers

import (
	"context"
	"fmt"
	"log"
	"sync"
	"time"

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

	// Require RabbitMQ
	if wm.deps.RabbitMQClient == nil {
		return fmt.Errorf("RabbitMQ client is required but not initialized")
	}

	// Create worker pool
	wm.pool = &WorkerPool{
		workers:     make([]Worker, 0, wm.config.WorkerCount),
		processors:  wm.processors,
		jobQueue:    make(chan *Job, wm.config.QueueSize),
		quit:        make(chan bool),
		workerCount: wm.config.WorkerCount,
	}

	// Use RabbitMQ worker
	rabbitMQWorker := NewRabbitMQWorker(wm.deps, wm.config, wm.pool.jobQueue)
	wm.pool.workers = append(wm.pool.workers, rabbitMQWorker)
	wm.deps.Logger.PrintInfo("Using RabbitMQ worker for background processing", map[string]string{
		"queue": wm.config.RabbitMQQueueName,
	})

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
		return fmt.Errorf("job queue full")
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
		} else {
			log.Printf("Job %s failed permanently after %d retries: %v", job.ID, job.Retries, err)
		}
	}
}
