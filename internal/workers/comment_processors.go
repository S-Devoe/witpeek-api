package workers

import (
	"context"
	"encoding/json"
	"fmt"
	"log"

	db "github.com/witpeek/internal/db/sqlc"
	"github.com/witpeek/internal/deps"
)

type CreateCommentProcessor struct {
	deps *deps.Dependencies
}

func NewCreateCommentProcessor(deps *deps.Dependencies) *CreateCommentProcessor {
	return &CreateCommentProcessor{deps: deps}
}

func (c *CreateCommentProcessor) JobType() JobType {
	return JobTypeCreateComment
}

func (p *CreateCommentProcessor) Process(ctx context.Context, job *Job) error {
	log.Printf("Processing comment job: %+v", job.Payload)

	payloadStr, ok := job.Payload["payload"].(string)
	if !ok {
		return fmt.Errorf("invalid payload field")
	}

	var payload struct {
		CommentID string `json:"commentID"`
		PostID    string `json:"postID"`
		UserID    string `json:"userID"`
		Content   string `json:"content"`
		Type      string `json:"type"`
	}

	if err := json.Unmarshal([]byte(payloadStr), &payload); err != nil {
		return fmt.Errorf("failed to unmarshal payload: %w", err)
	}

	switch payload.Type {
	case string(JobTypeCreateComment):
		return p.processCreateComment(
			ctx,
			payload.PostID,
			payload.UserID,
			payload.CommentID,
			payload.Content,
		)
	default:
		return fmt.Errorf("unknown action type: %s", payload.Type)
	}
}

func (c *CreateCommentProcessor) processCreateComment(ctx context.Context, postID, userID, commentID, content string) error {

	err := c.deps.Store.ExecTx(ctx, func(q *db.Queries) error {

		exists, err := q.PostExists(ctx, postID)
		if err != nil {
			return fmt.Errorf("failed to check post existence: %w", err)
		}
		if !exists {
			c.deps.Logger.PrintInfo("Skipping create comment for deleted/non-existent post", map[string]string{
				"post_id": postID,
				"user_id": userID,
			})
			return nil // Don't fail the job, just skip it
		}

		inserted, err := q.CreateCommentIfAbsent(ctx, db.CreateCommentIfAbsentParams{
			ID:        commentID,
			PostID:    postID,
			AuthorID:  userID,
			Content:   content,
			MediaData: nil,
		})
		if err != nil {
			return fmt.Errorf("failed to create post comment: %w", err)
		}
		if inserted == 0 {
			return nil // redelivered job: already created and counted
		}

		err = q.IncrementPostCommentCount(ctx, postID)
		if err != nil {
			return fmt.Errorf("failed to increment post comments: %w", err)
		}

		return nil
	})

	if err != nil {
		return err
	}

	return nil
}

type CommentLikeProcessor struct {
	deps *deps.Dependencies
}

func NewCommentLikeProcessor(deps *deps.Dependencies) *CommentLikeProcessor {
	return &CommentLikeProcessor{deps: deps}
}

func (c *CommentLikeProcessor) JobType() JobType {
	return JobTypeCommentReaction
}

func (p *CommentLikeProcessor) Process(ctx context.Context, job *Job) error {

	payloadStr, ok := job.Payload["payload"].(string)
	if !ok {
		return fmt.Errorf("invalid payload field")
	}

	var payload struct {
		Action    string `json:"action"`
		CommentID string `json:"commentID"`
		UserID    string `json:"userID"`
		Type      string `json:"type"`
		Timestamp int64  `json:"ts"`
		Delta     int64  `json:"delta"`
	}

	if !ok {
		return fmt.Errorf("invalid comment payload in job payload")
	}

	if err := json.Unmarshal([]byte(payloadStr), &payload); err != nil {
		return fmt.Errorf("failed to unmarshal payload: %w", err)
	}

	action := payload.Action

	switch action {
	case string(JobTypeCommentLike):
		return p.processLikeComment(ctx, payload.CommentID, payload.UserID)
	case string(JobTypeCommentUnlike):
		return p.processUnlikeComment(ctx, payload.CommentID, payload.UserID)
	default:
		return fmt.Errorf("unknown action type: %s", action)
	}
}

func (p *CommentLikeProcessor) processLikeComment(ctx context.Context, commentID, userID string) error {

	err := p.deps.Store.ExecTx(ctx, func(q *db.Queries) error {

		exists, err := q.CommentExists(ctx, commentID)
		if err != nil {
			return fmt.Errorf("failed to check comment existence: %w", err)
		}

		if !exists {
			p.deps.Logger.PrintInfo("Skipping like for deleted/non-existent comment", map[string]string{
				"comment_id": commentID,
				"user_id":    userID,
			})
			return nil
		}

		rows, err := q.LikeComment(ctx, db.LikeCommentParams{
			CommentID: commentID,
			UserID:    userID,
		})
		if err != nil {
			return fmt.Errorf("failed to create comment like: %w", err)
		}
		if rows == 0 {
			return nil // already liked: don't count it twice
		}

		err = q.IncrementCommentLikeCount(ctx, commentID)
		if err != nil {
			return fmt.Errorf("failed to increment comment likes: %w", err)
		}

		return nil
	})

	if err != nil {
		return err
	}

	return nil
}

func (p *CommentLikeProcessor) processUnlikeComment(ctx context.Context, commentID, userID string) error {

	err := p.deps.Store.ExecTx(ctx, func(q *db.Queries) error {

		exists, err := q.CommentExists(ctx, commentID)
		if err != nil {
			return fmt.Errorf("failed to check post existence: %w", err)
		}
		if !exists {
			p.deps.Logger.PrintInfo("Skipping unlike for deleted/non-existent comment", map[string]string{
				"comment_id": commentID,
				"user_id":    userID,
			})
			return nil
		}

		rows, err := q.UnlikeComment(ctx, db.UnlikeCommentParams{
			CommentID: commentID,
			UserID:    userID,
		})
		if err != nil {
			return fmt.Errorf("failed to delete comment like: %w", err)
		}
		if rows == 0 {
			return nil // was not liked: nothing to uncount
		}

		err = q.DecrementCommentLikeCount(ctx, commentID)
		if err != nil {
			return fmt.Errorf("failed to decrement comment likes: %w", err)
		}

		return nil
	})

	if err != nil {
		return err
	}

	return nil
}
