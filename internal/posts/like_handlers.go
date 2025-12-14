package posts

import (
	"fmt"
	"strconv"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/witpeek/helpers/responses"
	"github.com/witpeek/infra/rabbitmq"
	redisx "github.com/witpeek/infra/redis"
	tokenizer "github.com/witpeek/internal/auth_token"
	"github.com/witpeek/internal/middleware"
)

// @Accept json
// @Summary Like a post
// @Description Allows the logged-in user to like a post. Request is queued for processing via RabbitMQ.
// @Tags posts
// @Produce json
// @Param postId path string true "Post ID"
// @Success 200 {object} LikedPostResponse{} "Post like request queued"
// @Security BearerAuth
// @Router /posts/{postId}/like [post]
func (h *PostHandler) LikePostHandler(c *fiber.Ctx) error {
	postID := c.Params("postId")
	if postID == "" {
		return responses.BadRequest(c, fmt.Errorf("post ID is required"))
	}

	accessTokenPayload := c.Locals(middleware.AuthorizationPayloadKey).(*tokenizer.Payload)

	userID := accessTokenPayload.Sub
	if userID == "" {
		return responses.AuthRequired(c)
	}

	// Check if already liked in Redis (quick check)
	likesKey := redisx.PostLikeKey(postID)
	isLiked, err := h.Deps.RedisClient.Client.SIsMember(c.Context(), likesKey, userID).Result()
	if err != nil {
		h.Deps.Logger.PrintError(err, map[string]string{
			"action":  "check_like_status",
			"post_id": postID,
			"user_id": userID,
		})
		// Don't fail, continue with the request
	}

	if isLiked {
		return responses.BadRequest(c, fmt.Errorf("post already liked"))
	}

	timestamp := time.Now().Unix()

	// Publish event to RabbitMQ for processing
	if h.Deps.RabbitMQClient == nil {
		return responses.ServerError(c, fmt.Errorf("message queue not available"))
	}

	err = h.Deps.RabbitMQClient.PublishRaw(c.Context(), rabbitmq.QueueNamePosts, map[string]interface{}{
		"type":   "post_reaction",
		"action": "post_like",
		"post":   postID,
		"user":   userID,
		"ts":     timestamp,
	})
	if err != nil {
		h.Deps.Logger.PrintError(err, map[string]string{
			"action":  "publish_like_event",
			"post_id": postID,
			"user_id": userID,
		})
		return responses.ServerError(c, fmt.Errorf("failed to queue like request"))
	}

	return responses.OKResponse(c, &LikedPostResponse{
		Message: "Post like request queued",
		PostID:  postID,
		Liked:   true,
	})
}

// @Accept json
// @Summary Unlike a post
// @Description Allows the logged-in user to unlike a post. Request is queued for processing via RabbitMQ.
// @Tags posts
// @Produce json
// @Param postId path string true "Post ID"
// @Success 200 {object} LikedPostResponse{} "Post unlike request queued"
// @Security BearerAuth
// @Router /posts/{postId}/like [delete]
func (h *PostHandler) UnlikePostHandler(c *fiber.Ctx) error {
	postID := c.Params("postId")
	if postID == "" {
		return responses.BadRequest(c, fmt.Errorf("post ID is required"))
	}

	accessTokenPayload := c.Locals(middleware.AuthorizationPayloadKey).(*tokenizer.Payload)

	userID := accessTokenPayload.Sub
	if userID == "" {
		return responses.AuthRequired(c)
	}

	// Check if actually liked in Redis (quick check)
	likesKey := redisx.PostLikeKey(postID)
	isLiked, err := h.Deps.RedisClient.Client.SIsMember(c.Context(), likesKey, userID).Result()
	if err != nil {
		h.Deps.Logger.PrintError(err, map[string]string{
			"action":  "check_like_status",
			"post_id": postID,
			"user_id": userID,
		})
		// Don't fail, continue with the request
	}

	if !isLiked {
		return responses.BadRequest(c, fmt.Errorf("post was not liked"))
	}

	timestamp := time.Now().Unix()

	// Publish event to RabbitMQ for processing
	if h.Deps.RabbitMQClient == nil {
		return responses.ServerError(c, fmt.Errorf("message queue not available"))
	}

	err = h.Deps.RabbitMQClient.PublishRaw(c.Context(), rabbitmq.QueueNamePosts, map[string]interface{}{
		"type":   "post_reaction",
		"action": "post_unlike",
		"post":   postID,
		"user":   userID,
		"ts":     timestamp,
	})
	if err != nil {
		h.Deps.Logger.PrintError(err, map[string]string{
			"action":  "publish_unlike_event",
			"post_id": postID,
			"user_id": userID,
		})
		return responses.ServerError(c, fmt.Errorf("failed to queue unlike request"))
	}

	return responses.OKResponse(c, &LikedPostResponse{
		Message: "Post unlike request queued",
		PostID:  postID,
		Liked:   false,
	})
}

// @Accept json
// @Summary View a post
// @Description Allows the logged-in user to view a post. Immediate feedback via Redis; database sync happens asynchronously.
// @Tags posts
// @Produce json
// @Param postId path string true "Post ID"
// @Success 200 {object} ViewedPostResponse{} "Post viewed successfully"
// @Security BearerAuth
// @Router /posts/{postId}/view [post]
func (h *PostHandler) ViewPostHandler(c *fiber.Ctx) error {
	postID := c.Params("postId")
	if postID == "" {
		return responses.BadRequest(c, fmt.Errorf("post ID is required"))
	}

	accessTokenPayload := c.Locals(middleware.AuthorizationPayloadKey).(*tokenizer.Payload)

	userID := accessTokenPayload.Sub
	if userID == "" {
		return responses.AuthRequired(c)
	}

	// Redis key for deduplication (24-hour window)
	viewedKey := redisx.PostViewedKeyByUser(postID, userID)
	dedupeTTL := 24 * time.Hour
	timestamp := time.Now().Unix()

	// Check if already viewed (deduplication)
	exists, err := h.Deps.RedisClient.Client.Exists(c.Context(), viewedKey).Result()
	if err != nil {
		h.Deps.Logger.PrintError(err, map[string]string{
			"action":  "check_view_exists",
			"post_id": postID,
			"user_id": userID,
		})
		// Continue anyway - better to allow duplicate than fail
	}

	// If already viewed within dedupe window, return early
	if exists > 0 {
		return responses.OKResponse(c, &ViewedPostResponse{
			Message: "Already viewed",
			PostID:  postID,
			Viewed:  false,
		})
	}

	// Set dedupe key with TTL
	if err := h.Deps.RedisClient.Client.Set(c.Context(), viewedKey, "1", dedupeTTL).Err(); err != nil {
		h.Deps.Logger.PrintError(err, map[string]string{
			"action":  "set_view_dedupe",
			"post_id": postID,
			"user_id": userID,
		})
	}

	// Add to HyperLogLog for unique view count
	viewsHLLKey := redisx.PostViewHLLKey(postID)
	if err := h.Deps.RedisClient.Client.PFAdd(c.Context(), viewsHLLKey, userID).Err(); err != nil {
		h.Deps.Logger.PrintError(err, map[string]string{
			"action":  "pfadd_view",
			"post_id": postID,
		})
	}

	// Increment view count in metrics hash
	metricsKey := redisx.PostMetricsKey(postID)
	if err := h.Deps.RedisClient.Client.HIncrBy(c.Context(), metricsKey, "views", 1).Err(); err != nil {
		h.Deps.Logger.PrintError(err, map[string]string{
			"action":  "hincrby_views",
			"post_id": postID,
		})
	}

	// Update timestamp
	if err := h.Deps.RedisClient.Client.HSet(c.Context(), metricsKey, "updated_at", timestamp).Err(); err != nil {
		h.Deps.Logger.PrintError(err, map[string]string{
			"action":  "hset_updated_at",
			"post_id": postID,
		})
	}

	// Publish view event to RabbitMQ for async DB sync
	if h.Deps.RabbitMQClient != nil {
		if err := h.Deps.RabbitMQClient.PublishRaw(c.Context(), rabbitmq.QueueNamePosts, map[string]interface{}{
			"type": "post_view",
			"post": postID,
			"user": userID,
			"ts":   timestamp,
		}); err != nil {
			h.Deps.Logger.PrintError(err, map[string]string{
				"action":  "publish_view_event",
				"post_id": postID,
			})
		}
	}

	return responses.OKResponse(c, &ViewedPostResponse{
		Message: "View tracked",
		PostID:  postID,
		Viewed:  true,
	})
}

// GetPostMetricsHandler retrieves real-time metrics from Redis
func (h *PostHandler) GetPostMetricsHandler(c *fiber.Ctx) error {
	postID := c.Params("postId")
	if postID == "" {
		return responses.BadRequest(c, fmt.Errorf("post ID is required"))
	}

	// Redis keys for metrics
	likesKey := redisx.PostLikeKey(postID)
	metricsKey := redisx.PostMetricsKey(postID)
	viewsHLLKey := redisx.PostViewHLLKey(postID)

	result, err := redisx.GetPostMetricsScript.Run(c.Context(), h.Deps.RedisClient.Client,
		[]string{likesKey, metricsKey, viewsHLLKey}).Result()

	if err != nil {
		h.Deps.Logger.PrintError(err, map[string]string{
			"action":  "get_post_metrics",
			"post_id": postID,
		})
		return responses.ServerError(c, err)
	}

	// Parse Redis script results
	metrics := result.([]interface{})

	likesCount, _ := strconv.ParseInt(fmt.Sprintf("%v", metrics[0]), 10, 32)
	viewsFromHash, _ := strconv.ParseInt(fmt.Sprintf("%v", metrics[1]), 10, 32)
	uniqueViews, _ := strconv.ParseInt(fmt.Sprintf("%v", metrics[2]), 10, 32)
	commentsCount, _ := strconv.ParseInt(fmt.Sprintf("%v", metrics[3]), 10, 32)
	updatedAt, _ := strconv.ParseInt(fmt.Sprintf("%v", metrics[4]), 10, 64)

	return responses.OKResponse(c, fiber.Map{
		"post_id": postID,
		"metrics": fiber.Map{
			"likes_count":    int32(likesCount),
			"views_count":    int32(viewsFromHash),
			"unique_views":   int32(uniqueViews),
			"comments_count": int32(commentsCount),
			"updated_at":     time.Unix(updatedAt, 0),
		},
	})
}
