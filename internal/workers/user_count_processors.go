package workers

import (
	"context"
	"fmt"
	"time"

	"github.com/witpeek/internal/deps"
)

// PostCountProcessor handles real-time user post count increment/decrement
type PostCountProcessor struct {
	deps *deps.Dependencies
}

func NewPostCountProcessor(deps *deps.Dependencies) *PostCountProcessor {
	return &PostCountProcessor{deps: deps}
}

func (p *PostCountProcessor) JobType() JobType {
	return JobTypeUserPostCountIncrement
}

func (p *PostCountProcessor) Process(ctx context.Context, job *Job) error {
	userID, ok := job.Payload["user_id"].(string)
	if !ok {
		return fmt.Errorf("invalid user_id in job payload")
	}

	action, ok := job.Payload["action"].(string)
	if !ok {
		return fmt.Errorf("invalid action in job payload")
	}

	switch action {
	case string(JobTypeUserPostCountIncrement):
		if err := p.deps.Store.IncrementUserPostCount(ctx, userID); err != nil {
			return fmt.Errorf("failed to increment user post count: %w", err)
		}
	case string(JobTypeUserPostCountDecrement):
		if err := p.deps.Store.DecrementUserPostCount(ctx, userID); err != nil {
			return fmt.Errorf("failed to decrement user post count: %w", err)
		}
	default:
		return fmt.Errorf("unknown post count action: %s", action)
	}

	p.deps.Logger.PrintInfo("User post count updated", map[string]string{
		"user_id": userID,
		"action":  action,
	})

	return nil
}

// LikesCountRecalculationProcessor handles periodic recalculation of user likes counts
type LikesCountRecalculationProcessor struct {
	deps *deps.Dependencies
}

func NewLikesCountRecalculationProcessor(deps *deps.Dependencies) *LikesCountRecalculationProcessor {
	return &LikesCountRecalculationProcessor{deps: deps}
}

func (p *LikesCountRecalculationProcessor) JobType() JobType {
	return JobTypeLikesCountRecalculation
}

func (p *LikesCountRecalculationProcessor) Info() ProcessorInfo {
	return ProcessorInfo{
		Category:    CategoryUsers,
		Description: "Recalculates total likes count for all users from post_likes table",
		MaxRetries:  3,
		Timeout:     60 * time.Second,
	}
}

func (p *LikesCountRecalculationProcessor) Process(ctx context.Context, job *Job) error {
	p.deps.Logger.PrintInfo("Starting likes count recalculation for all users", nil)

	if err := p.deps.Store.RecalculateAllUsersLikesCounts(ctx); err != nil {
		return fmt.Errorf("failed to recalculate all users likes counts: %w", err)
	}

	p.deps.Logger.PrintInfo("Likes count recalculation completed", nil)
	return nil
}
