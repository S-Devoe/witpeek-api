package workers

import (
	"context"
	"fmt"
	"strconv"
	"time"

	redisx "github.com/witpeek/infra/redis"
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
	return JobTypePostReaction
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

	action, ok := job.Payload["action"].(string)
	if !ok {
		return fmt.Errorf("invalid action type in job payload")
	}

	switch action {
	case string(JobTypePostLike):
		return p.processLike(ctx, postID, userID)
	case string(JobTypePostUnlike):
		return p.processUnlike(ctx, postID, userID)
	default:
		return fmt.Errorf("unknown action type: %s", action)
	}
}

// syncLikeSet makes the Redis like set agree with the DB for one user. It is
// deferred inside the like/unlike transaction, so it runs while the
// per-(post, user) advisory lock is still held.
func (p *LikeProcessor) syncLikeSet(ctx context.Context, postID, userID string, liked bool) {
	if p.deps.RedisClient == nil {
		return
	}
	key := redisx.PostLikeKey(postID)
	var err error
	if liked {
		err = p.deps.RedisClient.Client.SAdd(ctx, key, userID).Err()
	} else {
		err = p.deps.RedisClient.Client.SRem(ctx, key, userID).Err()
	}
	if err != nil {
		p.deps.Logger.PrintError(err, map[string]string{
			"action":  "redis_sync_like_set",
			"post_id": postID,
			"user_id": userID,
		})
	}
}

func (p *LikeProcessor) processLike(ctx context.Context, postID, userID string) error {
	// Only count a like that was actually inserted, so a duplicate job (double
	// tap, or a RabbitMQ redelivery) cannot inflate the count.
	var inserted bool
	err := p.deps.Store.ExecTx(ctx, func(q *db.Queries) (txErr error) {
		exists, err := q.PostExists(ctx, postID)
		if err != nil {
			return fmt.Errorf("failed to check post existence: %w", err)
		}
		if !exists {
			p.deps.Logger.PrintInfo("Skipping like for deleted/non-existent post", map[string]string{
				"post_id": postID,
				"user_id": userID,
			})
			return nil
		}

		// Hold a per-(post, user) lock until commit and update the Redis like
		// set inside it: a concurrent like/unlike for the same pair waits, so
		// Redis ends up matching the DB even when two workers race.
		if err := q.LockPostLike(ctx, db.LockPostLikeParams{PostID: postID, UserID: userID}); err != nil {
			return fmt.Errorf("failed to lock post like: %w", err)
		}
		defer func() {
			if txErr == nil {
				p.syncLikeSet(ctx, postID, userID, true)
			}
		}()

		// Insert into post_likes table (ON CONFLICT DO NOTHING ensures idempotency)
		rows, err := q.LikePost(ctx, db.LikePostParams{
			PostID: postID,
			UserID: userID,
		})
		if err != nil {
			return fmt.Errorf("failed to create post like: %w", err)
		}
		if inserted = rows > 0; !inserted {
			return nil
		}

		err = q.IncrementPostLikeCount(ctx, postID)
		if err != nil {
			return fmt.Errorf("failed to increment post likes: %w", err)
		}

		return nil
	})

	if err != nil {
		return err
	}

	// Update Redis after successful DB operation
	if p.deps.RedisClient != nil {
		metricsKey := redisx.PostMetricsKey(postID)
		timestamp := time.Now().Unix()

		// Increment likes count in metrics hash
		if !inserted {
			// Already liked: nothing to count.
		} else if err := p.deps.RedisClient.Client.HIncrBy(ctx, metricsKey, "likes", 1).Err(); err != nil {
			p.deps.Logger.PrintError(err, map[string]string{
				"action":  "redis_hincrby_likes",
				"post_id": postID,
			})
		}

		// Update timestamp
		if err := p.deps.RedisClient.Client.HSet(ctx, metricsKey, "updated_at", timestamp).Err(); err != nil {
			p.deps.Logger.PrintError(err, map[string]string{
				"action":  "redis_hset_updated_at",
				"post_id": postID,
			})
		}

		p.deps.Logger.PrintInfo("Like processed successfully", map[string]string{
			"post_id": postID,
			"user_id": userID,
		})
	}

	return nil
}

func (p *LikeProcessor) processUnlike(ctx context.Context, postID, userID string) error {
	var removed bool
	err := p.deps.Store.ExecTx(ctx, func(q *db.Queries) (txErr error) {
		exists, err := q.PostExists(ctx, postID)
		if err != nil {
			return fmt.Errorf("failed to check post existence: %w", err)
		}
		if !exists {
			p.deps.Logger.PrintInfo("Skipping unlike for deleted/non-existent post", map[string]string{
				"post_id": postID,
				"user_id": userID,
			})
			return nil
		}

		// Hold a per-(post, user) lock until commit and update the Redis like
		// set inside it: a concurrent like/unlike for the same pair waits, so
		// Redis ends up matching the DB even when two workers race.
		if err := q.LockPostLike(ctx, db.LockPostLikeParams{PostID: postID, UserID: userID}); err != nil {
			return fmt.Errorf("failed to lock post like: %w", err)
		}
		defer func() {
			if txErr == nil {
				p.syncLikeSet(ctx, postID, userID, false)
			}
		}()

		rows, err := q.UnlikePost(ctx, db.UnlikePostParams{
			PostID: postID,
			UserID: userID,
		})
		if err != nil {
			return fmt.Errorf("failed to delete post like: %w", err)
		}
		if removed = rows > 0; !removed {
			return nil
		}

		err = q.DecrementPostLikeCount(ctx, postID)
		if err != nil {
			return fmt.Errorf("failed to decrement post likes: %w", err)
		}

		return nil
	})

	if err != nil {
		return err
	}

	// Update Redis after successful DB operation
	if p.deps.RedisClient != nil {
		metricsKey := redisx.PostMetricsKey(postID)
		timestamp := time.Now().Unix()

		// Decrement likes count in metrics hash
		if !removed {
			// Was not liked: nothing to uncount.
		} else if err := p.deps.RedisClient.Client.HIncrBy(ctx, metricsKey, "likes", -1).Err(); err != nil {
			p.deps.Logger.PrintError(err, map[string]string{
				"action":  "redis_hincrby_unlike",
				"post_id": postID,
			})
		}

		// Update timestamp
		if err := p.deps.RedisClient.Client.HSet(ctx, metricsKey, "updated_at", timestamp).Err(); err != nil {
			p.deps.Logger.PrintError(err, map[string]string{
				"action":  "redis_hset_updated_at",
				"post_id": postID,
			})
		}

		p.deps.Logger.PrintInfo("Unlike processed successfully", map[string]string{
			"post_id": postID,
			"user_id": userID,
		})
	}

	return nil
}

// BatchProcessor handles batch operations for efficiency
type BatchProcessor struct {
	deps   *deps.Dependencies
	config *Config
}

func NewBatchProcessor(deps *deps.Dependencies, config *Config) *BatchProcessor {
	return &BatchProcessor{
		deps:   deps,
		config: config,
	}
}

func (p *BatchProcessor) JobType() JobType {
	return JobTypeBatch
}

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

	return p.processBatchLikeUnlikeOperations(ctx, batchOps)
}

// processBatchOperations processes multiple operations efficiently
func (p *BatchProcessor) processBatchLikeUnlikeOperations(ctx context.Context, operations []BatchOperation) error {
	// Group operations by type for efficient batch processing
	likeOps := make([]BatchOperation, 0)
	unlikeOps := make([]BatchOperation, 0)

	for _, op := range operations {
		switch op.Action {
		case string(JobTypePostLike):
			likeOps = append(likeOps, op)
		case string(JobTypePostUnlike):
			unlikeOps = append(unlikeOps, op)
		}
	}

	if len(likeOps) > 0 {
		if err := p.processBatchLikes(ctx, likeOps); err != nil {
			return fmt.Errorf("failed to process batch likes: %w", err)
		}
	}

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

func (p *BatchProcessor) processBatchLikes(ctx context.Context, operations []BatchOperation) error {

	postGroups := make(map[string][]BatchOperation)
	for _, op := range operations {
		postGroups[op.EntityID] = append(postGroups[op.EntityID], op)
	}

	for postID, ops := range postGroups {
		err := p.deps.Store.ExecTx(ctx, func(q *db.Queries) error {

			exists, err := q.PostExists(ctx, postID)
			if err != nil {
				return fmt.Errorf("failed to check post existence: %w", err)
			}
			if !exists {
				p.deps.Logger.PrintInfo("Skipping batch likes for deleted/non-existent post", map[string]string{
					"post_id":         postID,
					"operation_count": fmt.Sprintf("%d", len(ops)),
				})
				return nil // Don't fail the transaction, just skip this post
			}

			likesAdded := 0

			for _, op := range ops {
				rows, err := q.LikePost(ctx, db.LikePostParams{
					PostID: op.EntityID,
					UserID: op.UserID,
				})
				if err != nil {
					p.deps.Logger.PrintError(err, map[string]string{
						"entity_id": op.EntityID,
						"user_id":   op.UserID,
						"action":    "batch_like",
					})
					// The statement error aborted the transaction; retry the batch.
					return err
				}
				if rows == 0 {
					continue // already liked
				}
				likesAdded++
			}

			if likesAdded > 0 {
				if err := q.AddPostLikeCount(ctx, db.AddPostLikeCountParams{ID: postID, Delta: int32(likesAdded)}); err != nil {
					return fmt.Errorf("failed to add post likes: %w", err)
				}
			}

			return nil
		})

		if err != nil {
			p.deps.Logger.PrintError(err, map[string]string{
				"post_id": postID,
				"action":  "batch_like_transaction",
			})
		}
	}

	return nil
}

func (p *BatchProcessor) processBatchUnlikes(ctx context.Context, operations []BatchOperation) error {

	postGroups := make(map[string][]BatchOperation)
	for _, op := range operations {
		postGroups[op.EntityID] = append(postGroups[op.EntityID], op)
	}

	for postID, ops := range postGroups {
		err := p.deps.Store.ExecTx(ctx, func(q *db.Queries) error {
			// First check if post exists
			exists, err := q.PostExists(ctx, postID)
			if err != nil {
				return fmt.Errorf("failed to check post existence: %w", err)
			}
			if !exists {
				p.deps.Logger.PrintInfo("Skipping batch unlikes for deleted/non-existent post", map[string]string{
					"post_id":         postID,
					"operation_count": fmt.Sprintf("%d", len(ops)),
				})
				return nil // Don't fail the transaction, just skip this post
			}

			unlikesRemoved := 0

			for _, op := range ops {
				rows, err := q.UnlikePost(ctx, db.UnlikePostParams{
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
					// The statement error aborted the transaction; retry the batch.
					return err
				}
				if rows == 0 {
					continue // was not liked
				}
				unlikesRemoved++
			}

			if unlikesRemoved > 0 {
				if err := q.AddPostLikeCount(ctx, db.AddPostLikeCountParams{ID: postID, Delta: -int32(unlikesRemoved)}); err != nil {
					return fmt.Errorf("failed to remove post likes: %w", err)
				}
			}

			return nil
		})

		if err != nil {
			p.deps.Logger.PrintError(err, map[string]string{
				"post_id": postID,
				"action":  "batch_unlike_transaction",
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

	_, ok = job.Payload["user"].(string)
	if !ok {
		return fmt.Errorf("invalid user ID in job payload")
	}

	// Update post views count in database
	err := p.deps.Store.IncrementPostViewCount(ctx, postID)
	if err != nil {
		return fmt.Errorf("failed to increment post views: %w", err)
	}

	// p.deps.Logger.PrintInfo("Post view tracked successfully", map[string]string{
	// 	"post_id": postID,
	// 	"user_id": userID,
	// })

	return nil
}
