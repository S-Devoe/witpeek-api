package livestream

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/redis/go-redis/v9"
	"github.com/witpeek/helpers"
	"github.com/witpeek/helpers/constants"
	"github.com/witpeek/helpers/responses"
	"github.com/witpeek/helpers/validations"
	redisx "github.com/witpeek/infra/redis"
	db "github.com/witpeek/internal/db/sqlc"
	"github.com/witpeek/internal/middleware"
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
// @Summary      Get Live Users
// @Description  Returns users who are currently live (stream not ended), with host name, image, latitude, longitude and streamId. Public alerts are cached for 30 s (invalidated whenever a stream is created or ended) and paginated by cursor. Private alerts are only returned to the host and the host's trusted contacts; they are included on the first page (no cursor) with isPrivate=true.
// @Tags         livestreams
// @Produce      json
// @Param        cursor query  string false "Cursor for pagination (ID of last item from previous page)"
// @Success      200    {object} responses.Envelope{data=livestream.LiveUsersResponse} "Live users; private alerts the viewer may see are first, with isPrivate=true"
// @Failure      400    {object} responses.ErrorResponse "Invalid cursor"
// @Failure      401    {object} responses.ErrorResponse "Missing or invalid token"
// @Security     BearerAuth
// @Router       /livestreams/live-users [get]
func (h *Handler) GetLiveUsersHandler(ctx fiber.Ctx) error {
	const limit = 200

	cursor := ctx.Query("cursor", "")

	if cursor != "" && !validations.IsValidULID(cursor) {
		return responses.BadRequest(ctx, fmt.Errorf("invalid cursor"))
	}

	viewerID, ok := getUserIDFromContext(ctx.Locals(middleware.AuthorizationPayloadKey))
	if !ok {
		return responses.AuthRequired(ctx)
	}

	goCtx, cancel := context.WithTimeout(context.Background(), constants.DefaultContextTimeout)
	defer cancel()

	// Only cache the first page (no cursor) to keep things simple. The cached
	// payload holds public alerts only, so it is the same for every viewer.
	isFirstPage := cursor == ""

	if isFirstPage && h.Deps.RedisClient != nil {
		cached, err := h.Deps.RedisClient.Client.Get(goCtx, redisx.LiveUsersCacheKey).Result()
		if err == nil && cached != "" {
			var cachedResp LiveUsersResponse
			if jsonErr := json.Unmarshal([]byte(cached), &cachedResp); jsonErr == nil {
				return responses.OKResponse(ctx, h.withPrivateLiveUsers(goCtx, viewerID, cachedResp))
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
			h.Deps.RedisClient.Client.Set(goCtx, redisx.LiveUsersCacheKey, b, liveUsersCacheTTL)
		}
	}

	if isFirstPage {
		resp = h.withPrivateLiveUsers(goCtx, viewerID, resp)
	}

	return responses.OKResponse(ctx, resp)
}

// withPrivateLiveUsers prepends the private alerts the viewer is allowed to
// see (their own, and those of hosts who have them as a trusted contact) to
// the shared public list. On error it returns the public list unchanged, so
// private alerts are never shown to the wrong people.
func (h *Handler) withPrivateLiveUsers(ctx context.Context, viewerID string, resp LiveUsersResponse) LiveUsersResponse {
	rows, err := h.Deps.Store.GetPrivateLiveUsersForViewer(ctx, viewerID)
	if err != nil {
		h.Deps.Logger.PrintError(err, map[string]string{
			"error":   err.Error(),
			"message": "failed to get private live users for viewer",
		})
		return resp
	}
	if len(rows) == 0 {
		return resp
	}

	results := make([]LiveUserResponse, 0, len(rows)+len(resp.Results))
	for _, row := range rows {
		results = append(results, LiveUserResponse{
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
			IsPrivate:    true,
		})
	}
	resp.Results = append(results, resp.Results...)
	return resp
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
