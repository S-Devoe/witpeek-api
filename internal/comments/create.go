package comments

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/witpeek/helpers"
	"github.com/witpeek/helpers/constants"
	"github.com/witpeek/helpers/responses"
	"github.com/witpeek/helpers/validations"
	"github.com/witpeek/helpers/validator"
	"github.com/witpeek/infra/rabbitmq"
	redisx "github.com/witpeek/infra/redis"
	tokenizer "github.com/witpeek/internal/auth_token"
	db "github.com/witpeek/internal/db/sqlc"
	"github.com/witpeek/internal/middleware"
)

// @Accept json
// @Summary Create a new comment for a post
// @Description Allows the logged-in user to create a new comment
// @Tags comments
// @Produce json
// @Param body body CreateCommentRequest true "Comment creation request"
// @Security BearerAuth
// @Router /comments [post]
func (h *CommentHandler) CreateCommentHandler(ctx *fiber.Ctx) error {
	accessTokenPayload := ctx.Locals(middleware.AuthorizationPayloadKey).(*tokenizer.Payload)
	userID := accessTokenPayload.Sub
	var req CreateCommentRequest

	if err := validations.ReadJSON(ctx, &req); err != nil {
		return responses.BadRequest(ctx, err)
	}
	commentID, err := helpers.GenerateULID()
	if err != nil {
		return responses.ServerError(ctx, err)
	}

	v := validator.New()
	validateCreateCommentRequest(v, &req)
	if !v.Valid() {
		return responses.ValidationFailed(ctx, v.Errors)
	}

	timestamp := time.Now().Unix()

	commentHashKey := redisx.CommentKey(commentID.String())
	createPostCommentKey := redisx.CreatePostCommentKey(req.PostID, commentID.String())
	metricsKey := redisx.CommentsMetricKey(commentID.String())

	result, err := redisx.CommentPostScript.Run(ctx.Context(), h.Deps.RedisClient.Client,
		[]string{
			commentHashKey,
			createPostCommentKey,
			metricsKey,
		}, commentID.String(), userID, req.PostID, req.Content, timestamp).Result()

	if err != nil {
		h.Deps.Logger.PrintError(err, map[string]string{
			"action":     "create_comment_redis",
			"post_id":    req.PostID,
			"comment_id": commentID.String(),
			"user_id":    userID,
		})
		return responses.ServerError(ctx, err)
	}

	success := result.(int64) == 1
	if !success {
		return responses.ServerError(ctx, fmt.Errorf("failed to create comment"))
	}

	// Publish comment event to RabbitMQ for async processing
	if h.Deps.RabbitMQClient != nil {
		event := map[string]any{
			"type":      "comment_create",
			"postID":    req.PostID,
			"userID":    userID,
			"commentID": commentID.String(),
			"content":   req.Content,
			"ts":        timestamp,
		}
		eventJSON, _ := json.Marshal(event)
		if err := h.Deps.RabbitMQClient.PublishRaw(ctx.Context(), rabbitmq.QueueNameComments, map[string]interface{}{
			"type":    "comment_create",
			"payload": string(eventJSON),
		}); err != nil {
			h.Deps.Logger.PrintError(err, map[string]string{
				"action":     "publish_comment_event",
				"comment_id": commentID.String(),
			})
		}
	}

	// Enqueue comment notification for post author
	goCtx, cancel := context.WithTimeout(context.Background(), constants.DefaultContextTimeout)
	defer cancel()

	// Get commenter info
	commenter, err := h.Deps.Store.GetUserByID(goCtx, userID)
	if err != nil {
		h.Deps.Logger.PrintError(err, map[string]string{
			"user_id": userID,
			"action":  "get_commenter_for_notification",
		})
	} else {
		// Get post info to find the author
		post, err := h.Deps.Store.GetPostByID(goCtx, db.GetPostByIDParams{
			ID:            req.PostID,
			CurrentUserID: helpers.StringOrNilToPGText(&userID),
		})
		if err != nil {
			h.Deps.Logger.PrintError(err, map[string]string{
				"post_id": req.PostID,
				"action":  "get_post_for_comment_notification",
			})
		} else {
			// Invalidate the post author's cached posts (comment count changed)
			if h.PostCacheInvalidator != nil {
				if err := h.PostCacheInvalidator.InvalidateAuthorPosts(goCtx, post.AuthorID); err != nil {
					h.Deps.Logger.PrintError(err, map[string]string{
						"author_id": post.AuthorID,
						"post_id":   req.PostID,
						"action":    "invalidate_cache_on_comment",
					})
				}
			}

			if post.AuthorID != userID { // Don't notify if commenting on own post
				commenterName := commenter.Name.String
				if !commenter.Name.Valid {
					commenterName = "Unknown User"
				}

				commentContent := ""
				if req.Content != nil {
					commentContent = *req.Content
				}

				err = h.NotificationEnqueuer.EnqueueCommentNotification(
					goCtx,
					post.AuthorID,
					commenterName,
					commentContent,
					req.PostID,
				)
				if err != nil {
					h.Deps.Logger.PrintError(err, map[string]string{
						"post_id":    req.PostID,
						"comment_id": commentID.String(),
						"action":     "enqueue_comment_notification",
					})
				}
			}
		}
	}

	return responses.OKResponse(ctx, fiber.Map{
		"commentId": commentID.String(),
		"message":   "Comment created successfully",
	})
}
