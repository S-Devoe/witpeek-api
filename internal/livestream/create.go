package livestream

import (
	"context"
	"fmt"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/witpeek/helpers"
	"github.com/witpeek/helpers/constants"
	"github.com/witpeek/helpers/responses"
	"github.com/witpeek/helpers/validations"
	"github.com/witpeek/helpers/validator"
	db "github.com/witpeek/internal/db/sqlc"
	"github.com/witpeek/internal/middleware"
)

// CreateLiveStreamHandler creates a new live stream
// @Summary Create Live Stream
// @Description Creates a new live stream and sends notifications to followers and nearby users
// @Tags livestreams
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param body body CreateLiveStreamRequest true "Live stream details"
// @Success 201 {object} LiveStreamResponse
// @Router /livestreams [post]
func (h *Handler) CreateLiveStreamHandler(ctx *fiber.Ctx) error {
	var req CreateLiveStreamRequest

	if err := validations.ReadJSON(ctx, &req); err != nil {
		return responses.BadRequest(ctx, err)
	}

	v := validator.New()
	ValidateCreateLiveStream(v, &req)
	if !v.Valid() {
		return responses.ValidationFailed(ctx, v.Errors)
	}

	// Get authenticated user
	userPayload := ctx.Locals(middleware.AuthorizationPayloadKey)
	hostID, ok := getUserIDFromContext(userPayload)
	if !ok {
		return responses.AuthRequired(ctx)
	}

	// Check if user already has an active stream
	goCtx, cancel := context.WithTimeout(context.Background(), constants.DefaultContextTimeout)
	defer cancel()

	existingStream, err := h.Deps.Store.GetActiveLiveStreamByHostID(goCtx, hostID)
	if err == nil && existingStream.ID != "" {
		return responses.Conflict(ctx, "you already have an active live stream")
	}

	// Generate IDs
	streamULID, err := helpers.GenerateULID()
	if err != nil {
		return responses.ServerError(ctx, err)
	}

	streamID := fmt.Sprintf("stream_%s", streamULID.String())
	roomULID, _ := helpers.GenerateULID()
	roomID := fmt.Sprintf("room_%s", roomULID.String())

	// Determine initial status
	status := db.LiveStreamStatusScheduled
	if req.ScheduledStartTime == nil || req.ScheduledStartTime.Before(time.Now()) {
		status = db.LiveStreamStatusLive
	}

	// Create live stream
	arg := db.CreateLiveStreamParams{
		ID:                 streamULID.String(),
		HostID:             hostID,
		StreamID:           streamID,
		RoomID:             roomID,
		Title:              req.Title,
		Description:        stringToText(req.Description),
		ThumbnailUrl:       stringToText(req.ThumbnailURL),
		Status:             status,
		ScheduledStartTime: timeToTimestamp(req.ScheduledStartTime),
		LocationCode:       req.LocationCode,
		StMakepoint:        req.Longitude,
		StMakepoint_2:      req.Latitude,
		IsPublic:           req.IsPublic,
		AllowComments:      req.AllowComments,
		AllowScreenShare:   req.AllowScreenShare,
		MaxViewers:         int32ToInt4(req.MaxViewers),
		IsPremium:          req.IsPremium,
		TicketPrice:        stringToNumeric(req.TicketPrice),
	}

	stream, err := h.Deps.Store.CreateLiveStream(goCtx, arg)
	if err != nil {
		h.Deps.Logger.PrintError(err, map[string]string{
			"error":   err.Error(),
			"message": "failed to create live stream",
		})
		return responses.ServerError(ctx, err)
	}

	// If stream is live, enqueue notification job to worker
	if status == db.LiveStreamStatusLive {
		// Get host info for notification
		host, err := h.Deps.Store.GetUserByID(goCtx, hostID)
		if err != nil {
			h.Deps.Logger.PrintError(err, map[string]string{
				"error":   err.Error(),
				"message": "failed to get host info for notification",
			})
		} else {
			hostName := fmt.Sprintf("%s %s", host.FirstName.String, host.LastName.String)
			if hostName == " " {
				hostName = host.Username.String
			}

			// Enqueue notification job to worker (efficient, non-blocking, with retries)
			err = h.NotificationEnqueuer.EnqueueLiveStreamNotification(
				goCtx,
				stream.ID,
				hostID,
				hostName,
				req.Title,
				req.Latitude,
				req.Longitude,
			)
			if err != nil {
				h.Deps.Logger.PrintError(err, map[string]string{
					"error":     err.Error(),
					"stream_id": stream.ID,
					"host_id":   hostID,
					"action":    "enqueue_livestream_notification",
				})
			} else {
				h.Deps.Logger.PrintInfo("Live stream notification job enqueued successfully", map[string]string{
					"stream_id": stream.ID,
					"host_id":   hostID,
					"host_name": hostName,
				})
			}
		}
	}

	// Generate GetStream credentials for the host
	var streamCredentials *StreamCredentials
	if h.Deps.GetStreamClient != nil {
		credentials, err := h.Deps.GetStreamClient.GenerateLiveStreamCredentials(hostID, streamID)
		if err != nil {
			h.Deps.Logger.PrintError(err, map[string]string{
				"error":   err.Error(),
				"message": "failed to generate GetStream credentials",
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
	} else {
		h.Deps.Logger.PrintWarn("GetStream not configured - stream created without credentials", map[string]string{
			"stream_id": stream.ID,
			"warning":   "Set GET_STREAM_API_KEY and GET_STREAM_API_SECRET in environment",
		})
	}

	// Build response - manually since we don't have the joined data
	response := LiveStreamResponse{
		ID:                 stream.ID,
		HostID:             stream.HostID,
		StreamID:           stream.StreamID,
		RoomID:             stream.RoomID,
		Title:              stream.Title,
		Description:        textToStringPtr(stream.Description),
		ThumbnailURL:       textToStringPtr(stream.ThumbnailUrl),
		Status:             stream.Status,
		ScheduledStartTime: timestampToTimePtr(stream.ScheduledStartTime),
		ActualStartTime:    timestampToTimePtr(stream.ActualStartTime),
		EndTime:            timestampToTimePtr(stream.EndTime),
		LocationCode:       stream.LocationCode,
		Latitude:           req.Latitude,
		Longitude:          req.Longitude,
		ViewerCount:        stream.ViewerCount,
		TotalViews:         stream.TotalViews,
		PeakViewerCount:    stream.PeakViewerCount,
		LikeCount:          stream.LikeCount,
		CommentCount:       stream.CommentCount,
		ShareCount:         stream.ShareCount,
		IsPublic:           stream.IsPublic,
		AllowComments:      stream.AllowComments,
		AllowScreenShare:   stream.AllowScreenShare,
		MaxViewers:         int4ToInt32Ptr(stream.MaxViewers),
		IsPremium:          stream.IsPremium,
		TicketPrice:        numericToStringPtr(stream.TicketPrice),
		StreamCredentials:  streamCredentials,
		CreatedAt:          stream.CreatedAt.Time,
		UpdatedAt:          stream.UpdatedAt.Time,
	}

	return responses.OKResponse(ctx, response, "live stream created successfully")
}
