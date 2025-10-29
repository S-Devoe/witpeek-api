package workers

import (
	"context"
	"encoding/json"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/witpeek/helpers"
	redisx "github.com/witpeek/infra/redis"
	"github.com/witpeek/internal/deps"
)

// NotificationCleanupScheduler schedules periodic cleanup of old notifications
type NotificationCleanupScheduler struct {
	deps        *deps.Dependencies
	redisClient *redis.Client
	jobCreator  *NotificationJobCreator
	ticker      *time.Ticker
	stopChan    chan bool
}

// NewNotificationCleanupScheduler creates a new cleanup scheduler
func NewNotificationCleanupScheduler(deps *deps.Dependencies) *NotificationCleanupScheduler {
	return &NotificationCleanupScheduler{
		deps:        deps,
		redisClient: deps.RedisClient.Client,
		jobCreator:  NewNotificationJobCreator(),
		stopChan:    make(chan bool),
	}
}

// Start begins the periodic cleanup scheduling
func (s *NotificationCleanupScheduler) Start() {
	// Run cleanup every 24 hours
	s.ticker = time.NewTicker(24 * time.Hour)

	// Run once immediately on startup
	go s.scheduleCleanup()

	go func() {
		for {
			select {
			case <-s.ticker.C:
				s.scheduleCleanup()
			case <-s.stopChan:
				return
			}
		}
	}()

	s.deps.Logger.PrintInfo("Notification cleanup scheduler started", map[string]string{
		"interval": "24h",
	})
}

// Stop stops the cleanup scheduler
func (s *NotificationCleanupScheduler) Stop() {
	if s.ticker != nil {
		s.ticker.Stop()
	}
	close(s.stopChan)
	s.deps.Logger.PrintInfo("Notification cleanup scheduler stopped", nil)
}

// scheduleCleanup creates and enqueues a cleanup job
func (s *NotificationCleanupScheduler) scheduleCleanup() {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	// Create cleanup job for notifications older than 90 days
	job := s.jobCreator.CreateNotificationCleanupJob(90)

	// Generate job ID
	jobID, err := helpers.GenerateULID()
	if err != nil {
		s.deps.Logger.PrintError(err, map[string]string{
			"action": "generate_cleanup_job_id",
		})
		return
	}

	// Serialize job payload
	payloadJSON, err := json.Marshal(job.Payload)
	if err != nil {
		s.deps.Logger.PrintError(err, map[string]string{
			"action": "serialize_cleanup_job",
		})
		return
	}

	// Prepare Redis stream fields
	fields := map[string]interface{}{
		"id":      jobID.String(),
		"type":    string(job.Type),
		"payload": string(payloadJSON),
	}

	// Add to general workers stream (since this is a system job)
	streamName := redisx.StreamNameGeneral
	_, err = s.redisClient.XAdd(ctx, &redis.XAddArgs{
		Stream: streamName,
		Values: fields,
	}).Result()

	if err != nil {
		s.deps.Logger.PrintError(err, map[string]string{
			"action":      "enqueue_cleanup_job",
			"stream_name": streamName,
		})
		return
	}

	s.deps.Logger.PrintInfo("Notification cleanup job scheduled", map[string]string{
		"job_id":      jobID.String(),
		"stream_name": streamName,
	})
}
