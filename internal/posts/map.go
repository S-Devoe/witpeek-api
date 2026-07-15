package posts

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/gofiber/fiber/v2"
	"github.com/witpeek/helpers/constants"
	"github.com/witpeek/helpers/responses"
)

// GetPostsForMapResponse is the payload for the map view: a flat list of the
// posts from the last 24 hours, with no pagination.
type GetPostsForMapResponse struct {
	Results []PostResponse `json:"results"`
}

// @Summary Get posts for the map
// @Description Returns every non-deleted post created in the last 24 hours (up to
// @Description 500, newest first) for the map view. No geo bucketing and no
// @Description pagination — each post carries its coordinates so the client can
// @Description pin it. The payload is the same for all viewers and is cached
// @Description globally in Redis for a short window, so is_liked is always false.
// @Tags posts
// @Accept json
// @Produce json
// @Success 200 {object} GetPostsForMapResponse "Map posts retrieved successfully"
// @Security BearerAuth
// @Router /posts/map [get]
func (h *PostHandler) GetPostsForMapHandler(c *fiber.Ctx) error {
	goCtx, cancel := context.WithTimeout(c.Context(), constants.DefaultContextTimeout)
	defer cancel()

	// Serve from the global cache when warm — this endpoint is hit by everyone.
	if cached, ok := h.getCachedMapPosts(goCtx); ok {
		return responses.OKResponse(c, cached)
	}

	rows, err := h.Deps.Store.GetPostsForMap(goCtx)
	if err != nil {
		h.Deps.Logger.PrintError(err, map[string]string{
			"action": "get_posts_for_map",
			"error":  err.Error(),
		})
		return responses.ServerError(c, fmt.Errorf("Failed to fetch map posts"))
	}

	results := make([]PostResponse, 0, len(rows))
	for _, row := range rows {
		results = append(results, ToMapPostResponse(row))
	}

	resp := GetPostsForMapResponse{Results: results}
	h.cacheMapPosts(goCtx, resp) // best-effort; never fail the request on cache errors
	return responses.OKResponse(c, resp)
}

// getCachedMapPosts returns the cached map payload when present.
func (h *PostHandler) getCachedMapPosts(ctx context.Context) (GetPostsForMapResponse, bool) {
	var out GetPostsForMapResponse
	if h.Deps.RedisClient == nil {
		return out, false
	}
	cached, err := h.Deps.RedisClient.Client.Get(ctx, MapPostsCacheKey).Result()
	if err != nil {
		return out, false
	}
	if err := json.Unmarshal([]byte(cached), &out); err != nil {
		return out, false
	}
	return out, true
}

// cacheMapPosts stores the map payload under a single global key with a short TTL.
func (h *PostHandler) cacheMapPosts(ctx context.Context, resp GetPostsForMapResponse) {
	if h.Deps.RedisClient == nil {
		return
	}
	data, err := json.Marshal(resp)
	if err != nil {
		return
	}
	if err := h.Deps.RedisClient.Client.Set(ctx, MapPostsCacheKey, data, MapPostsCacheTTL).Err(); err != nil {
		h.Deps.Logger.PrintError(err, map[string]string{
			"action": "cache_map_posts",
			"error":  err.Error(),
		})
	}
}
