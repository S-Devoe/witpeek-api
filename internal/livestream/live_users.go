package livestream

import (
	"context"
	"encoding/json"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/redis/go-redis/v9"
	"github.com/witpeek/helpers"
	"github.com/witpeek/helpers/constants"
	"github.com/witpeek/helpers/responses"
	redisx "github.com/witpeek/infra/redis"
	db "github.com/witpeek/internal/db/sqlc"
)

const (
	// liveUsersCacheTTL is intentionally short so newly-started/ended streams
	// appear quickly even when explicit invalidation hasn't fired.
	liveUsersCacheTTL = 30 * time.Second
)

// GetLiveUsersHandler returns all users who are currently hosting an active live stream.
//
// @Summary      Get Live Users
// @Description  Returns users who are currently live (stream not ended), with host name, image, latitude, longitude and streamId. Results are cached for 30 s and the cache is invalidated whenever a stream is created or ended.
// @Tags         livestreams
// @Produce      json
// @Param        limit  query  int  false  "Max results per page (default 200, max 500)"
// @Param        page   query  int  false  "Page number (default 1)"
// @Success      200    {array}   LiveUserResponse
// @Security     BearerAuth
// @Router       /livestreams/live-users [get]
func (h *Handler) GetLiveUsersHandler(ctx *fiber.Ctx) error {
	limit := ctx.QueryInt("limit", 200)
	page := ctx.QueryInt("page", 1)

	if limit > 500 {
		limit = 500
	}
	if limit < 1 {
		limit = 1
	}
	if page < 1 {
		page = 1
	}
	offset := (page - 1) * limit

	goCtx, cancel := context.WithTimeout(context.Background(), constants.DefaultContextTimeout)
	defer cancel()

	// Only cache the first page with the default limit to keep things simple.
	isDefaultPage := page == 1 && limit == 200

	if isDefaultPage && h.Deps.RedisClient != nil {
		cached, err := h.Deps.RedisClient.Client.Get(goCtx, redisx.LiveUsersCacheKey).Result()
		if err == nil && cached != "" {
			var result []LiveUserResponse
			if jsonErr := json.Unmarshal([]byte(cached), &result); jsonErr == nil {
				return responses.OKResponse(ctx, result)
			}
		}
	}

	rows, err := h.Deps.Store.GetActiveLiveUsers(goCtx, db.GetActiveLiveUsersParams{
		Limit:  int32(limit),
		Offset: int32(offset),
	})
	if err != nil {
		h.Deps.Logger.PrintError(err, map[string]string{
			"error":   err.Error(),
			"message": "failed to get active live users",
		})
		return responses.ServerError(ctx, err)
	}

	result := make([]LiveUserResponse, 0, len(rows))
	for _, row := range rows {
		result = append(result, LiveUserResponse{
			ID:           row.ID,
			HostID:       row.HostID,
			StreamID:     row.StreamID,
			HostName:     helpers.PGTextToString(row.HostName),
			HostUsername: helpers.PGTextToString(row.HostUsername),
			HostImageURL: helpers.PGTextToStringOrNil(row.HostImageUrl),
			LocationCode: row.LocationCode,
			Latitude:     row.Latitude,
			Longitude:    row.Longitude,
			ViewerCount:  row.ViewerCount,
		})
	}

	// Cache the default-page result.
	if isDefaultPage && h.Deps.RedisClient != nil {
		if b, jsonErr := json.Marshal(result); jsonErr == nil {
			// Fire-and-forget; do not block the response on cache write.
			h.Deps.RedisClient.Client.SetEx(goCtx, redisx.LiveUsersCacheKey, b, liveUsersCacheTTL)
		}
	}

	return responses.OKResponse(ctx, result)
}

// invalidateLiveUsersCache removes the cached live-users list so the next
// request re-fetches from the database.  Call this whenever a stream starts
// or ends so the list stays up-to-date immediately.
func invalidateLiveUsersCache(ctx context.Context, redisClient *redis.Client) {
	if redisClient == nil {
		return
	}
	redisClient.Del(ctx, redisx.LiveUsersCacheKey)
}
