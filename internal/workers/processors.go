package workers

import (
	"context"
	"fmt"
	"strconv"
	"time"

	db "github.com/witpeek/internal/db/sqlc"
	"github.com/witpeek/internal/deps"
)

// LikeProcessor handles like/unlike operations
type LikeProcessor struct {
	deps *deps.Dependencies
}

// NewLikeProcessor creates a new like processor
func NewLikeProcessor(deps *deps.Dependencies) *LikeProcessor {
	return &LikeProcessor{deps: deps}
}

// JobType returns the job type this processor handles
func (p *LikeProcessor) JobType() JobType {
	return JobTypePostLike
}

// Process processes like/unlike jobs
func (p *LikeProcessor) Process(ctx context.Context, job *Job) error {
	postID, ok := job.Payload["post"].(string)
	if !ok {
		return fmt.Errorf("invalid post ID in job payload")
	}

	userID, ok := job.Payload["user"].(string)
	if !ok {
		return fmt.Errorf("invalid user ID in job payload")
	}

	action, ok := job.Payload["type"].(string)
	if !ok {
		return fmt.Errorf("invalid action type in job payload")
	}

	switch action {
	case "like":
		return p.processLike(ctx, postID, userID)
	case "unlike":
		return p.processUnlike(ctx, postID, userID)
	default:
		return fmt.Errorf("unknown action type: %s", action)
	}
}

// processLike handles liking a post
func (p *LikeProcessor) processLike(ctx context.Context, postID, userID string) error {
	// Create like record
	err := p.deps.Store.LikePost(ctx, db.LikePostParams{
		PostID: postID,
		UserID: userID,
	})
	if err != nil {
		return fmt.Errorf("failed to create post like: %w", err)
	}

	// Update post likes count
	err = p.deps.Store.IncrementPostLikeCount(ctx, postID)
	if err != nil {
		return fmt.Errorf("failed to increment post likes: %w", err)
	}

	p.deps.Logger.PrintInfo("Post liked successfully", map[string]string{
		"post_id": postID,
		"user_id": userID,
	})

	return nil
}

// processUnlike handles unliking a post
func (p *LikeProcessor) processUnlike(ctx context.Context, postID, userID string) error {
	// Delete like record
	err := p.deps.Store.UnlikePost(ctx, db.UnlikePostParams{
		PostID: postID,
		UserID: userID,
	})
	if err != nil {
		return fmt.Errorf("failed to delete post like: %w", err)
	}

	// Update post likes count
	err = p.deps.Store.DecrementPostLikeCount(ctx, postID)
	if err != nil {
		return fmt.Errorf("failed to decrement post likes: %w", err)
	}

	p.deps.Logger.PrintInfo("Post unliked successfully", map[string]string{
		"post_id": postID,
		"user_id": userID,
	})

	return nil
}

// BatchProcessor handles batch operations for efficiency
type BatchProcessor struct {
	deps   *deps.Dependencies
	config *Config
}

// NewBatchProcessor creates a new batch processor
func NewBatchProcessor(deps *deps.Dependencies, config *Config) *BatchProcessor {
	return &BatchProcessor{
		deps:   deps,
		config: config,
	}
}

// JobType returns the job type this processor handles
func (p *BatchProcessor) JobType() JobType {
	return JobTypeBatch
}

// Process processes batch operations
func (p *BatchProcessor) Process(ctx context.Context, job *Job) error {
	operations, ok := job.Payload["operations"].([]interface{})
	if !ok {
		return fmt.Errorf("invalid operations in batch job payload")
	}

	var batchOps []BatchOperation
	for _, op := range operations {
		opMap, ok := op.(map[string]interface{})
		if !ok {
			continue
		}

		batchOp := BatchOperation{
			JobType:  JobType(opMap["job_type"].(string)),
			EntityID: opMap["entity_id"].(string),
			UserID:   opMap["user_id"].(string),
			Action:   opMap["action"].(string),
		}

		if delta, ok := opMap["delta"].(string); ok {
			if d, err := strconv.Atoi(delta); err == nil {
				batchOp.Delta = d
			}
		}

		if ts, ok := opMap["ts"].(string); ok {
			if timestamp, err := strconv.ParseInt(ts, 10, 64); err == nil {
				batchOp.Timestamp = time.Unix(timestamp, 0)
			}
		}

		batchOps = append(batchOps, batchOp)
	}

	return p.processBatchOperations(ctx, batchOps)
}

// processBatchOperations processes multiple operations efficiently
func (p *BatchProcessor) processBatchOperations(ctx context.Context, operations []BatchOperation) error {
	// Group operations by type for efficient batch processing
	likeOps := make([]BatchOperation, 0)
	unlikeOps := make([]BatchOperation, 0)

	for _, op := range operations {
		switch op.Action {
		case "like":
			likeOps = append(likeOps, op)
		case "unlike":
			unlikeOps = append(unlikeOps, op)
		}
	}

	// Process likes in batch
	if len(likeOps) > 0 {
		if err := p.processBatchLikes(ctx, likeOps); err != nil {
			return fmt.Errorf("failed to process batch likes: %w", err)
		}
	}

	// Process unlikes in batch
	if len(unlikeOps) > 0 {
		if err := p.processBatchUnlikes(ctx, unlikeOps); err != nil {
			return fmt.Errorf("failed to process batch unlikes: %w", err)
		}
	}

	p.deps.Logger.PrintInfo("Batch operations processed", map[string]string{
		"total_ops": fmt.Sprintf("%d", len(operations)),
		"likes":     fmt.Sprintf("%d", len(likeOps)),
		"unlikes":   fmt.Sprintf("%d", len(unlikeOps)),
	})

	return nil
}

// processBatchLikes processes multiple likes efficiently
func (p *BatchProcessor) processBatchLikes(ctx context.Context, operations []BatchOperation) error {
	for _, op := range operations {
		// Create like record (ignore if exists due to ON CONFLICT DO NOTHING)
		err := p.deps.Store.LikePost(ctx, db.LikePostParams{
			PostID: op.EntityID,
			UserID: op.UserID,
		})
		if err != nil {
			// Log error but continue with other operations
			p.deps.Logger.PrintError(err, map[string]string{
				"entity_id": op.EntityID,
				"user_id":   op.UserID,
				"action":    "batch_like",
			})
			continue
		}

		// Update post likes count
		err = p.deps.Store.IncrementPostLikeCount(ctx, op.EntityID)
		if err != nil {
			p.deps.Logger.PrintError(err, map[string]string{
				"entity_id": op.EntityID,
				"action":    "increment_likes",
			})
		}
	}

	return nil
}

// processBatchUnlikes processes multiple unlikes efficiently
func (p *BatchProcessor) processBatchUnlikes(ctx context.Context, operations []BatchOperation) error {
	for _, op := range operations {
		// Delete like record
		err := p.deps.Store.UnlikePost(ctx, db.UnlikePostParams{
			PostID: op.EntityID,
			UserID: op.UserID,
		})
		if err != nil {
			// Log error but continue with other operations
			p.deps.Logger.PrintError(err, map[string]string{
				"entity_id": op.EntityID,
				"user_id":   op.UserID,
				"action":    "batch_unlike",
			})
			continue
		}

		// Update post likes count
		err = p.deps.Store.DecrementPostLikeCount(ctx, op.EntityID)
		if err != nil {
			p.deps.Logger.PrintError(err, map[string]string{
				"entity_id": op.EntityID,
				"action":    "decrement_likes",
			})
		}
	}

	return nil
}

// ViewProcessor handles view tracking operations
type ViewProcessor struct {
	deps *deps.Dependencies
}

// NewViewProcessor creates a new view processor
func NewViewProcessor(deps *deps.Dependencies) *ViewProcessor {
	return &ViewProcessor{deps: deps}
}

// JobType returns the job type this processor handles
func (p *ViewProcessor) JobType() JobType {
	return JobTypePostView
}

// Process processes view tracking jobs
func (p *ViewProcessor) Process(ctx context.Context, job *Job) error {
	postID, ok := job.Payload["post"].(string)
	if !ok {
		return fmt.Errorf("invalid post ID in job payload")
	}

	userID, ok := job.Payload["user"].(string)
	if !ok {
		return fmt.Errorf("invalid user ID in job payload")
	}

	// Update post views count in database
	err := p.deps.Store.IncrementPostViewCount(ctx, postID)
	if err != nil {
		return fmt.Errorf("failed to increment post views: %w", err)
	}

	p.deps.Logger.PrintInfo("Post view tracked successfully", map[string]string{
		"post_id": postID,
		"user_id": userID,
	})

	return nil
}
