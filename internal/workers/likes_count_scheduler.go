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

// LikesCountScheduler schedules periodic recalculation of user likes counts
type LikesCountScheduler struct {
	deps           *deps.Dependencies
	rabbitMQClient *rabbitmq.RabbitMQClient
	ticker         *time.Ticker
	stopChan       chan bool
}

// NewLikesCountScheduler creates a new likes count scheduler
func NewLikesCountScheduler(deps *deps.Dependencies) *LikesCountScheduler {
	return &LikesCountScheduler{
		deps:           deps,
		rabbitMQClient: deps.RabbitMQClient,
		stopChan:       make(chan bool),
	}
}

// Start begins the periodic likes count recalculation scheduling
func (s *LikesCountScheduler) Start() {
	s.ticker = time.NewTicker(20 * time.Minute)

	// Run once immediately on startup to backfill
	go s.scheduleRecalculation()

	go func() {
		for {
			select {
			case <-s.ticker.C:
				s.scheduleRecalculation()
			case <-s.stopChan:
				return
			}
		}
	}()

	s.deps.Logger.PrintInfo("Likes count scheduler started", map[string]string{
		"interval": "20m",
	})
}

// Stop stops the likes count scheduler
func (s *LikesCountScheduler) Stop() {
	if s.ticker != nil {
		s.ticker.Stop()
	}
	close(s.stopChan)
	s.deps.Logger.PrintInfo("Likes count scheduler stopped", nil)
}

// scheduleRecalculation creates and enqueues a likes count recalculation job
func (s *LikesCountScheduler) scheduleRecalculation() {
	if s.rabbitMQClient == nil {
		s.deps.Logger.PrintError(fmt.Errorf("RabbitMQ client not available"), map[string]string{
			"action": "schedule_likes_count_recalculation",
		})
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	jobID, err := helpers.GenerateULID()
	if err != nil {
		s.deps.Logger.PrintError(err, map[string]string{
			"action": "generate_likes_count_job_id",
		})
		return
	}

	payload := map[string]interface{}{}
	payloadJSON, err := json.Marshal(payload)
	if err != nil {
		s.deps.Logger.PrintError(err, map[string]string{
			"action": "serialize_likes_count_job",
		})
		return
	}

	fields := map[string]interface{}{
		"id":      jobID.String(),
		"type":    string(JobTypeLikesCountRecalculation),
		"payload": string(payloadJSON),
	}

	err = s.rabbitMQClient.PublishRaw(ctx, rabbitmq.QueueNameUsers, fields)
	if err != nil {
		s.deps.Logger.PrintError(err, map[string]string{
			"action": "enqueue_likes_count_job_rabbitmq",
			"queue":  rabbitmq.QueueNameUsers,
		})
		return
	}

	s.deps.Logger.PrintInfo("Likes count recalculation job scheduled", map[string]string{
		"job_id": jobID.String(),
		"queue":  rabbitmq.QueueNameUsers,
	})
}
