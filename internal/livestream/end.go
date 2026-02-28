package livestream

import (
	"context"
	"fmt"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/witpeek/helpers/constants"
	"github.com/witpeek/helpers/responses"
	db "github.com/witpeek/internal/db/sqlc"
	"github.com/witpeek/internal/middleware"
)

// EndLiveStreamHandler ends a live stream
// @Summary End Live Stream
// @Description Ends a live stream and updates all viewer metrics
// @Tags livestreams
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param streamId path string true "Stream ID"
// @Success 200 {object} map[string]interface{}
// @Router /livestreams/{streamId}/end [post]
func (h *Handler) EndLiveStreamHandler(ctx *fiber.Ctx) error {
	streamID := ctx.Params("streamId")
	if streamID == "" {
		return responses.BadRequest(ctx, fmt.Errorf("stream ID is required"))
	}

	userPayload := ctx.Locals(middleware.AuthorizationPayloadKey)
	userID, ok := getUserIDFromContext(userPayload)
	if !ok {
		return responses.AuthRequired(ctx)
	}

	goCtx, cancel := context.WithTimeout(context.Background(), constants.DefaultContextTimeout)
	defer cancel()

	stream, err := h.Deps.Store.GetLiveStreamByID(goCtx, streamID)
	if err != nil {
		h.Deps.Logger.PrintError(err, map[string]string{
			"error":     err.Error(),
			"stream_id": streamID,
			"action":    "get_stream_for_end",
		})
		return responses.NotFound(ctx, "live stream not found")
	}

	if stream.HostID != userID {
		return responses.BadRequest(ctx, fmt.Errorf("only the host can end the stream"))
	}

	// Check if stream is already ended
	if stream.Status == db.LiveStreamStatusEnded || stream.Status == db.LiveStreamStatusCancelled {
		return responses.BadRequest(ctx, fmt.Errorf("stream is already ended"))
	}

	// Update stream status to ended
	err = h.Deps.Store.UpdateLiveStreamStatus(goCtx, db.UpdateLiveStreamStatusParams{
		ID:     streamID,
		Status: db.LiveStreamStatusEnded,
	})
	if err != nil {
		h.Deps.Logger.PrintError(err, map[string]string{
			"error":     err.Error(),
			"stream_id": streamID,
			"action":    "update_stream_status_ended",
		})
		return responses.ServerError(ctx, err)
	}

	// Remove user live status from Redis
	if h.Deps.RedisClient != nil {
		if err := RemoveUserLiveStatus(goCtx, h.Deps.RedisClient.Client, userID); err != nil {
			h.Deps.Logger.PrintError(err, map[string]string{
				"error":     err.Error(),
				"host_id":   userID,
				"stream_id": streamID,
				"action":    "remove_user_live_status",
			})
			// Don't fail the request, just log the error
		}

		// Invalidate the live-users cache so this ended stream disappears immediately.
		invalidateLiveUsersCache(goCtx, h.Deps.RedisClient.Client)
	}

	// Calculate stream duration
	var duration int64
	if stream.ActualStartTime.Valid {
		duration = time.Since(stream.ActualStartTime.Time).Milliseconds() / 1000 // seconds
	}

	h.Deps.Logger.PrintInfo("Live stream ended", map[string]string{
		"stream_id":    streamID,
		"host_id":      userID,
		"duration_sec": fmt.Sprintf("%d", duration),
		"peak_viewers": fmt.Sprintf("%d", stream.PeakViewerCount),
		"total_views":  fmt.Sprintf("%d", stream.TotalViews),
	})

	return responses.OKResponse(ctx, map[string]interface{}{
		"message":       "Live stream ended successfully",
		"stream_id":     streamID,
		"duration":      duration,
		"total_views":   stream.TotalViews,
		"peak_viewers":  stream.PeakViewerCount,
		"viewer_count":  stream.ViewerCount,
		"comment_count": stream.CommentCount,
	})
}
