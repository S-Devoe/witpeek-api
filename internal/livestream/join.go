package livestream

import (
	"context"
	"fmt"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/witpeek/helpers"
	"github.com/witpeek/helpers/constants"
	"github.com/witpeek/helpers/responses"
	db "github.com/witpeek/internal/db/sqlc"
	"github.com/witpeek/internal/middleware"
)

// JoinLiveStreamHandler allows a user to join a live stream
// @Summary Join Live Stream
// @Description Join a live stream and receive viewer credentials for watching and chatting
// @Tags livestreams
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param streamId path string true "Stream ID"
// @Success 200 {object} JoinLiveStreamResponse
// @Router /livestreams/{streamId}/join [post]
func (h *Handler) JoinLiveStreamHandler(ctx *fiber.Ctx) error {
	streamID := ctx.Params("streamId")
	if streamID == "" {
		return responses.BadRequest(ctx, fmt.Errorf("stream ID is required"))
	}

	// Get authenticated user
	userPayload := ctx.Locals(middleware.AuthorizationPayloadKey)
	userID, ok := getUserIDFromContext(userPayload)
	if !ok {
		return responses.AuthRequired(ctx)
	}

	goCtx, cancel := context.WithTimeout(context.Background(), constants.DefaultContextTimeout)
	defer cancel()

	// Get stream details
	stream, err := h.Deps.Store.GetLiveStreamByID(goCtx, streamID)
	if err != nil {
		h.Deps.Logger.PrintError(err, map[string]string{
			"error":     err.Error(),
			"stream_id": streamID,
			"action":    "get_stream_for_join",
		})
		return responses.NotFound(ctx, "live stream not found")
	}

	// Check if stream is live or scheduled to start soon
	if stream.Status != db.LiveStreamStatusLive {
		if stream.Status == db.LiveStreamStatusScheduled {
			// Allow joining 5 minutes before scheduled start
			if stream.ScheduledStartTime.Valid {
				scheduledTime := stream.ScheduledStartTime.Time
				if time.Until(scheduledTime) > 5*time.Minute {
					return responses.BadRequest(ctx, fmt.Errorf("stream hasn't started yet"))
				}
			} else {
				return responses.BadRequest(ctx, fmt.Errorf("stream hasn't started yet"))
			}
		} else {
			return responses.BadRequest(ctx, fmt.Errorf("stream is not available (status: %s)", stream.Status))
		}
	}

	// Check if stream is public or if user has access
	if !stream.IsPublic {
		// If premium, check if user has purchased ticket
		if stream.IsPremium {
			// TODO: Check if user has purchased ticket
			// For now, return error
			return responses.BadRequest(ctx, fmt.Errorf("this is a premium stream, ticket required"))
		}
	}

	// Upsert viewer record (creates or updates last activity)
	viewerULID, err := helpers.GenerateULID()
	if err != nil {
		return responses.ServerError(ctx, err)
	}

	viewer, err := h.Deps.Store.UpsertLiveStreamViewer(goCtx, db.UpsertLiveStreamViewerParams{
		ID:       viewerULID.String(),
		StreamID: streamID,
		UserID:   userID,
	})
	if err != nil {
		h.Deps.Logger.PrintError(err, map[string]string{
			"error":     err.Error(),
			"stream_id": streamID,
			"user_id":   userID,
			"action":    "upsert_viewer",
		})
		return responses.ServerError(ctx, err)
	}

	viewerID := viewer.ID

	// Increment viewer count and total views
	err = h.Deps.Store.IncrementLiveStreamViewerCount(goCtx, streamID)
	if err != nil {
		h.Deps.Logger.PrintError(err, map[string]string{
			"error":     err.Error(),
			"stream_id": streamID,
			"action":    "increment_viewer_count",
		})
	}

	// Generate GetStream viewer credentials
	var streamCredentials *StreamCredentials
	if h.Deps.GetStreamClient != nil {
		credentials, err := h.Deps.GetStreamClient.GenerateViewerCredentials(userID, stream.StreamID)
		if err != nil {
			h.Deps.Logger.PrintError(err, map[string]string{
				"error":   err.Error(),
				"message": "failed to generate GetStream viewer credentials",
			})
		} else {
			streamCredentials = &StreamCredentials{
				APIKey:    credentials.APIKey,
				UserToken: credentials.UserToken,
				UserID:    credentials.UserID,
				CallID:    credentials.CallID,
				CallType:  credentials.CallType,
			}
		}
	}

	if streamCredentials == nil {
		return responses.ServerError(ctx, fmt.Errorf("failed to generate stream credentials"))
	}

	// Build stream response using helper function
	streamResponse := mapLiveStreamToResponse(stream)

	response := JoinLiveStreamResponse{
		ViewerID:          viewerID,
		StreamID:          streamID,
		CallID:            stream.StreamID,
		StreamCredentials: streamCredentials,
		Stream:            &streamResponse,
		Message:           "Successfully joined live stream",
	}

	h.Deps.Logger.PrintInfo("User joined live stream", map[string]string{
		"user_id":   userID,
		"stream_id": streamID,
		"viewer_id": viewerID,
	})

	return responses.OKResponse(ctx, response)
}

// LeaveLiveStreamHandler allows a user to leave a live stream
// @Summary Leave Live Stream
// @Description Leave a live stream and update viewer metrics
// @Tags livestreams
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param streamId path string true "Stream ID"
// @Success 200 {object} map[string]string
// @Router /livestreams/{streamId}/leave [post]
func (h *Handler) LeaveLiveStreamHandler(ctx *fiber.Ctx) error {
	streamID := ctx.Params("streamId")
	if streamID == "" {
		return responses.BadRequest(ctx, fmt.Errorf("stream ID is required"))
	}

	// Get authenticated user
	userPayload := ctx.Locals(middleware.AuthorizationPayloadKey)
	userID, ok := getUserIDFromContext(userPayload)
	if !ok {
		return responses.AuthRequired(ctx)
	}

	goCtx, cancel := context.WithTimeout(context.Background(), constants.DefaultContextTimeout)
	defer cancel()

	// Update viewer's watch duration
	// Calculate watch duration based on current time (joined_at is tracked in DB)
	watchDuration := int32(time.Now().Unix()) // This will be calculated in the query

	err := h.Deps.Store.UpdateViewerWatchDuration(goCtx, db.UpdateViewerWatchDurationParams{
		StreamID:             streamID,
		UserID:               userID,
		WatchDurationSeconds: pgtype.Int4{Int32: watchDuration, Valid: true},
	})
	if err != nil {
		h.Deps.Logger.PrintError(err, map[string]string{
			"error":     err.Error(),
			"stream_id": streamID,
			"user_id":   userID,
			"action":    "update_watch_duration",
		})
		// Don't return error, continue with decrement
	}

	// Decrement viewer count
	err = h.Deps.Store.DecrementLiveStreamViewerCount(goCtx, streamID)
	if err != nil {
		h.Deps.Logger.PrintError(err, map[string]string{
			"error":     err.Error(),
			"stream_id": streamID,
			"action":    "decrement_viewer_count",
		})
	}

	h.Deps.Logger.PrintInfo("User left live stream", map[string]string{
		"user_id":   userID,
		"stream_id": streamID,
	})

	return responses.OKResponse(ctx, map[string]string{
		"message": "Successfully left live stream",
	})
}
