package workers

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/witpeek/helpers"
	"github.com/witpeek/infra/rabbitmq"
	"github.com/witpeek/internal/deps"
)

// NotificationCleanupScheduler schedules periodic cleanup of old notifications
type NotificationCleanupScheduler struct {
	deps           *deps.Dependencies
	rabbitMQClient *rabbitmq.RabbitMQClient
	jobCreator     *NotificationJobCreator
	ticker         *time.Ticker
	stopChan       chan bool
}

// NewNotificationCleanupScheduler creates a new cleanup scheduler
func NewNotificationCleanupScheduler(deps *deps.Dependencies) *NotificationCleanupScheduler {
	return &NotificationCleanupScheduler{
		deps:           deps,
		rabbitMQClient: deps.RabbitMQClient,
		jobCreator:     NewNotificationJobCreator(),
		stopChan:       make(chan bool),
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
	if s.rabbitMQClient == nil {
		s.deps.Logger.PrintError(fmt.Errorf("RabbitMQ client not available"), map[string]string{
			"action": "schedule_cleanup",
		})
		return
	}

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

	// Prepare fields
	fields := map[string]interface{}{
		"id":      jobID.String(),
		"type":    string(job.Type),
		"payload": string(payloadJSON),
	}

	// Publish to RabbitMQ
	err = s.rabbitMQClient.PublishRaw(ctx, rabbitmq.QueueNameGeneral, fields)
	if err != nil {
		s.deps.Logger.PrintError(err, map[string]string{
			"action": "enqueue_cleanup_job_rabbitmq",
			"queue":  rabbitmq.QueueNameGeneral,
		})
		return
	}

	s.deps.Logger.PrintInfo("Notification cleanup job scheduled to RabbitMQ", map[string]string{
		"job_id": jobID.String(),
		"queue":  rabbitmq.QueueNameGeneral,
	})
}
