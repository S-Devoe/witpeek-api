package comments

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/witpeek/helpers/responses"
	"github.com/witpeek/infra/rabbitmq"
	redisx "github.com/witpeek/infra/redis"
	tokenizer "github.com/witpeek/internal/auth_token"
	"github.com/witpeek/internal/middleware"
)

type LikedCommentResponse struct {
	Message   string `json:"message"`
	CommentID string `json:"commentId"`
	Liked     bool   `json:"liked"`
}

// @Accept json
// @Summary Like a comment
// @Description Allows the logged-in user to like a comment. Immediate feedback via Redis; database sync happens asynchronously.
// @Tags comments
// @Produce json
// @Param commentId path string true "Comment ID"
// @Success 200 {object} LikedCommentResponse{} "Comment liked successfully"
// @Security BearerAuth
// @Router /comments/{commentId}/like [post]
func (h *CommentHandler) LikeCommentHandler(c *fiber.Ctx) error {
	commentID := c.Params("commentId")
	if commentID == "" {
		return responses.BadRequest(c, fmt.Errorf("comment ID is required"))
	}

	accessTokenPayload := c.Locals(middleware.AuthorizationPayloadKey).(*tokenizer.Payload)

	userID := accessTokenPayload.Sub
	if userID == "" {
		return responses.AuthRequired(c)
	}

	timestamp := time.Now().Unix()

	likesKey := redisx.CommentLikesKey(commentID)
	commentMetricsKey := redisx.CommentsMetricKey(commentID)

	result, err := redisx.LikeCommentScript.Run(c.Context(), h.Deps.RedisClient.Client,
		[]string{likesKey, commentMetricsKey},
		userID, commentID, timestamp).Result()

	if err != nil {
		h.Deps.Logger.PrintError(err, map[string]string{
			"action":     "like_comment_redis",
			"comment_id": commentID,
			"user_id":    userID,
		})
		return responses.ServerError(c, err)
	}

	liked := result.(int64) == 1
	if !liked {
		return responses.BadRequest(c, fmt.Errorf("comment already liked"))
	}

	// Publish like event to RabbitMQ for async processing
	if h.Deps.RabbitMQClient != nil {
		event := map[string]interface{}{
			"type":    "comment_reaction",
			"action":  "comment_like",
			"comment": commentID,
			"user":    userID,
			"delta":   1,
			"ts":      timestamp,
		}
		eventJSON, _ := json.Marshal(event)
		if err := h.Deps.RabbitMQClient.PublishRaw(c.Context(), rabbitmq.QueueNameComments, map[string]interface{}{
			"type":    "comment_reaction",
			"payload": string(eventJSON),
		}); err != nil {
			h.Deps.Logger.PrintError(err, map[string]string{
				"action":     "publish_comment_like_event",
				"comment_id": commentID,
			})
		}
	}

	return responses.OKResponse(c, &LikedCommentResponse{
		Message:   "Comment liked successfully",
		CommentID: commentID,
		Liked:     true,
	})
}

// @Accept json
// @Summary Unlike a comment
// @Description Allows the logged-in user to unlike a comment. Immediate feedback via Redis; database sync happens asynchronously.
// @Tags comments
// @Produce json
// @Param commentId path string true "Comment ID"
// @Success 200 {object} LikedCommentResponse{} "Comment unliked successfully"
// @Security BearerAuth
// @Router /comments/{commentId}/unlike [delete]
func (h *CommentHandler) UnlikeCommentHandler(c *fiber.Ctx) error {
	commentID := c.Params("commentId")
	if commentID == "" {
		return responses.BadRequest(c, fmt.Errorf("comment ID is required"))
	}

	accessTokenPayload := c.Locals(middleware.AuthorizationPayloadKey).(*tokenizer.Payload)

	userID := accessTokenPayload.Sub
	if userID == "" {
		return responses.AuthRequired(c)
	}

	timestamp := time.Now().Unix()

	likesKey := redisx.CommentLikesKey(commentID)
	metricsKey := redisx.CommentsMetricKey(commentID)

	result, err := redisx.UnlikeCommentScript.Run(c.Context(), h.Deps.RedisClient.Client,
		[]string{likesKey, metricsKey},
		userID, commentID, timestamp).Result()

	if err != nil {
		h.Deps.Logger.PrintError(err, map[string]string{
			"action":     "unlike_comment_redis",
			"comment_id": commentID,
			"user_id":    userID,
		})
		return responses.ServerError(c, err)
	}

	unliked := result.(int64) == 1

	if !unliked {
		return responses.BadRequest(c, fmt.Errorf("comment %s was not liked", commentID))
	}

	// Publish unlike event to RabbitMQ for async processing
	if h.Deps.RabbitMQClient != nil {
		event := map[string]interface{}{
			"type":    "comment_reaction",
			"action":  "comment_unlike",
			"comment": commentID,
			"user":    userID,
			"delta":   -1,
			"ts":      timestamp,
		}
		eventJSON, _ := json.Marshal(event)
		if err := h.Deps.RabbitMQClient.PublishRaw(c.Context(), rabbitmq.QueueNameComments, map[string]interface{}{
			"type":    "comment_reaction",
			"payload": string(eventJSON),
		}); err != nil {
			h.Deps.Logger.PrintError(err, map[string]string{
				"action":     "publish_comment_unlike_event",
				"comment_id": commentID,
			})
		}
	}

	return responses.OKResponse(c, &LikedCommentResponse{
		Message:   "Comment unliked successfully",
		CommentID: commentID,
		Liked:     false,
	})
}
