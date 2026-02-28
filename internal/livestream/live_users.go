package livestream

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/redis/go-redis/v9"
	"github.com/witpeek/helpers"
	"github.com/witpeek/helpers/constants"
	"github.com/witpeek/helpers/responses"
	"github.com/witpeek/helpers/validations"
	redisx "github.com/witpeek/infra/redis"
	db "github.com/witpeek/internal/db/sqlc"
)

const (
	// liveUsersCacheTTL is intentionally short so newly-started/ended streams
	// appear quickly even when explicit invalidation hasn't fired.
	liveUsersCacheTTL = 30 * time.Second
)

// LiveUsersResponse wraps the cursor-paginated live users list.
type LiveUsersResponse struct {
	Results    []LiveUserResponse `json:"results"`
	HasMore    bool               `json:"hasMore"`
	NextCursor string             `json:"nextCursor,omitempty"`
}

// GetLiveUsersHandler returns all users who are currently hosting an active live stream.
//
// @Summary      Get Live Users
// @Description  Returns users who are currently live (stream not ended), with host name, image, latitude, longitude and streamId. Results are cached for 30 s and the cache is invalidated whenever a stream is created or ended. Uses cursor-based pagination.
// @Tags         livestreams
// @Produce      json
// @Param        cursor query  string false "Cursor for pagination (ID of last item from previous page)"
// @Success      200    {object} LiveUsersResponse
// @Security     BearerAuth
// @Router       /livestreams/live-users [get]
func (h *Handler) GetLiveUsersHandler(ctx *fiber.Ctx) error {
	const limit = 200

	cursor := ctx.Query("cursor", "")

	if cursor != "" && !validations.IsValidULID(cursor) {
		return responses.BadRequest(ctx, fmt.Errorf("invalid cursor"))
	}

	goCtx, cancel := context.WithTimeout(context.Background(), constants.DefaultContextTimeout)
	defer cancel()

	// Only cache the first page (no cursor) to keep things simple.
	isFirstPage := cursor == ""

	if isFirstPage && h.Deps.RedisClient != nil {
		cached, err := h.Deps.RedisClient.Client.Get(goCtx, redisx.LiveUsersCacheKey).Result()
		if err == nil && cached != "" {
			var cachedResp LiveUsersResponse
			if jsonErr := json.Unmarshal([]byte(cached), &cachedResp); jsonErr == nil {
				return responses.OKResponse(ctx, cachedResp)
			}
		}
	}

	rows, err := h.Deps.Store.GetActiveLiveUsers(goCtx, db.GetActiveLiveUsersParams{
		Limit:  int32(limit) + 1, // fetch one extra to determine hasMore
		Cursor: cursor,
	})
	if err != nil {
		h.Deps.Logger.PrintError(err, map[string]string{
			"error":   err.Error(),
			"message": "failed to get active live users",
		})
		return responses.ServerError(ctx, err)
	}

	hasMore := len(rows) > limit
	if hasMore {
		rows = rows[:limit]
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

	nextCursor := ""
	if hasMore && len(result) > 0 {
		nextCursor = result[len(result)-1].ID
	}

	resp := LiveUsersResponse{
		Results:    result,
		HasMore:    hasMore,
		NextCursor: nextCursor,
	}

	// Cache the first-page result.
	if isFirstPage && h.Deps.RedisClient != nil {
		if b, jsonErr := json.Marshal(resp); jsonErr == nil {
			h.Deps.RedisClient.Client.SetEx(goCtx, redisx.LiveUsersCacheKey, b, liveUsersCacheTTL)
		}
	}

	return responses.OKResponse(ctx, resp)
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
