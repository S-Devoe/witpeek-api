package posts

import (
	"fmt"
	"strconv"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/witpeek/helpers/responses"
	redisx "github.com/witpeek/infra/redis"
	tokenizer "github.com/witpeek/internal/auth_token"
	"github.com/witpeek/internal/middleware"
)

// @Accept json
// @Summary Like a post
// @Description Allows the logged-in user to like a post. Immediate feedback via Redis; database sync happens asynchronously.
// @Tags posts
// @Produce json
// @Param postId path string true "Post ID"
// @Success 200 {object} LikedPostResponse{} "Post liked successfully"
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

	timestamp := time.Now().Unix()

	likesKey := redisx.PostLikeKey(postID)
	metricsKey := redisx.PostMetricsKey(postID)
	streamKey := redisx.StreamNamePosts

	result, err := redisx.LikePostScript.Run(c.Context(), h.Deps.RedisClient.Client,
		[]string{likesKey, metricsKey, streamKey},
		userID, postID, timestamp).Result()

	if err != nil {
		h.Deps.Logger.PrintError(err, map[string]string{
			"action":  "like_post_redis",
			"post_id": postID,
			"user_id": userID,
		})
		return responses.ServerError(c, err)
	}

	liked := result.(int64) == 1
	if !liked {
		return responses.BadRequest(c, fmt.Errorf("post already liked"))
	}

	// Invalidate cached posts for this viewer (since IsLiked status changed)
	if err := h.InvalidateViewerPostsCache(c.Context(), userID); err != nil {
		h.Deps.Logger.PrintError(err, map[string]string{
			"action":  "invalidate_viewer_cache_on_like",
			"user_id": userID,
			"post_id": postID,
		})
	}

	// Invalidate single post cache (since LikesCount changed)
	if err := h.InvalidateSinglePostCache(c.Context(), postID); err != nil {
		h.Deps.Logger.PrintError(err, map[string]string{
			"action":  "invalidate_single_post_cache_on_like",
			"post_id": postID,
		})
	}

	return responses.OKResponse(c, &LikedPostResponse{
		Message: "Post liked successfully",
		PostID:  postID,
		Liked:   true,
	})
}

// @Accept json
// @Summary Unlike a post
// @Description Allows the logged-in user to unlike a post. Immediate feedback via Redis; database sync happens asynchronously.
// @Tags posts
// @Produce json
// @Param postId path string true "Post ID"
// @Success 200 {object} LikedPostResponse{} "Post unliked successfully"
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

	timestamp := time.Now().Unix()

	likesKey := redisx.PostLikeKey(postID)
	metricsKey := redisx.PostMetricsKey(postID)
	streamKey := redisx.StreamNamePosts

	result, err := redisx.UnlikePostScript.Run(c.Context(), h.Deps.RedisClient.Client,
		[]string{likesKey, metricsKey, streamKey},
		userID, postID, timestamp).Result()

	if err != nil {
		h.Deps.Logger.PrintError(err, map[string]string{
			"action":  "unlike_post_redis",
			"post_id": postID,
			"user_id": userID,
		})
		return responses.ServerError(c, err)
	}

	unliked := result.(int64) == 1

	if !unliked {
		return responses.BadRequest(c, fmt.Errorf("post was not liked"))
	}

	// Invalidate cached posts for this viewer (since IsLiked status changed)
	if err := h.InvalidateViewerPostsCache(c.Context(), userID); err != nil {
		h.Deps.Logger.PrintError(err, map[string]string{
			"action":  "invalidate_viewer_cache_on_unlike",
			"user_id": userID,
			"post_id": postID,
		})
	}

	// Invalidate single post cache (since LikesCount changed)
	if err := h.InvalidateSinglePostCache(c.Context(), postID); err != nil {
		h.Deps.Logger.PrintError(err, map[string]string{
			"action":  "invalidate_single_post_cache_on_unlike",
			"post_id": postID,
		})
	}

	// Return immediate success - worker will sync to database
	return responses.OKResponse(c, &LikedPostResponse{
		Message: "Post unliked successfully",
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

	// Get user ID from auth middleware (optional for views)
	accessTokenPayload := c.Locals(middleware.AuthorizationPayloadKey).(*tokenizer.Payload)

	userID := accessTokenPayload.Sub
	if userID == "" {
		return responses.AuthRequired(c)
	}

	// Redis keys for view tracking with deduplication
	viewedKey := redisx.PostViewedKeyByUser(postID, userID)
	viewsHLLKey := redisx.PostViewHLLKey(postID)
	metricsKey := redisx.PostMetricsKey(postID)
	streamKey := redisx.StreamNamePosts

	// 24-hour deduplication window
	dedupeTTL := 24 * 60 * 60 // 24 hours in seconds
	timestamp := time.Now().Unix()

	result, err := redisx.ViewPostScript.Run(c.Context(), h.Deps.RedisClient.Client,
		[]string{viewedKey, viewsHLLKey, metricsKey, streamKey},
		userID, postID, dedupeTTL, timestamp).Result()

	if err != nil {
		h.Deps.Logger.PrintError(err, map[string]string{
			"action":   "view_post_redis",
			"post_id":  postID,
			"user_key": userID,
		})
		return responses.ServerError(c, err)
	}

	newView := result.(int64) == 1

	return responses.OKResponse(c, &ViewedPostResponse{
		Message: "View tracked",
		PostID:  postID,
		Viewed:  newView,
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
