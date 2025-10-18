package workers

import (
	"context"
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
	log.Println("Processing create comment job:", job.Payload)

	commentID, ok := job.Payload["comment"].(string)
	if !ok {
		return fmt.Errorf("invalid comment ID in job payload")
	}

	postID, ok := job.Payload["post"].(string)
	if !ok {
		return fmt.Errorf("invalid post ID in job payload")
	}

	userID, ok := job.Payload["user"].(string)
	if !ok {
		return fmt.Errorf("invalid user ID in job payload")
	}

	content, ok := job.Payload["content"].(string)
	if !ok {
		return fmt.Errorf("invalid content in job payload")
	}

	action, ok := job.Payload["type"].(string)
	if !ok {
		return fmt.Errorf("invalid action type in job payload")
	}

	switch action {
	case string(JobTypeCreateComment):
		return p.processCreateComment(ctx, postID, userID, commentID, content)
	default:
		return fmt.Errorf("unknown action type: %s", action)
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

		_, err = q.CreateComment(ctx, db.CreateCommentParams{
			ID:        commentID,
			PostID:    postID,
			AuthorID:  userID,
			Content:   content,
			MediaData: nil,
		})
		if err != nil {
			return fmt.Errorf("failed to create post comment: %w", err)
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
