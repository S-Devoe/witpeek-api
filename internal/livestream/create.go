package livestream

import (
	"context"
	"fmt"

	"github.com/gofiber/fiber/v3"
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
// @Description Starts a live stream (alert). Who is notified and who can see it on the map follows the host's alert
// @Description settings at the moment it starts: public alerts notify followers, trusted contacts and nearby users and
// @Description show on the map for everyone; private alerts notify and are visible only to the host's trusted contacts.
// @Tags livestreams
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param body body CreateLiveStreamRequest true "Live stream details"
// @Success 200 {object} responses.Envelope{data=livestream.LiveStreamResponse} "Stream created with host credentials"
// @Failure 409 {object} responses.ErrorResponse "You already have an ongoing stream; call GET /livestreams/me/active to rejoin or end it"
// @Failure 422 {object} responses.ErrorResponse "Validation failed"
// @Router /livestreams [post]
func (h *Handler) CreateLiveStreamHandler(ctx fiber.Ctx) error {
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
	goCtx, cancel := context.WithTimeout(ctx.Context(), constants.DefaultContextTimeout)
	defer cancel()

	existingStream, err := h.Deps.Store.GetActiveLiveStreamByHostID(goCtx, hostID)
	if err == nil && existingStream.ID != "" {
		return responses.Conflict(ctx, "you already have an active live stream; use GET /livestreams/me/active to rejoin or end it")
	}

	// Generate IDs
	streamULID, err := helpers.GenerateULID()
	if err != nil {
		return responses.ServerError(ctx, err)
	}

	roomULID, _ := helpers.GenerateULID()
	roomID := fmt.Sprintf("room_%s", roomULID.String())

	// The host's alert settings decide who is notified and who can see the
	// stream on the map. Snapshot the visibility on the stream so changing the
	// setting mid-stream doesn't expose (or hide) an alert that already started.
	alertType := string(db.AlertTypePublic)
	alertRadius := float64(10000) // default 10km
	if alertSettings, alertErr := h.Deps.Store.GetAlertSettingsByUserID(goCtx, hostID); alertErr == nil {
		alertType = string(alertSettings.AlertType)
		alertRadius = alertSettings.AlertRadius
	}
	isPublic := alertType != string(db.AlertTypePrivate)

	// Create live stream
	arg := db.CreateLiveStreamParams{
		ID:           streamULID.String(),
		HostID:       hostID,
		StreamID:     streamULID.String(),
		RoomID:       roomID,
		LocationCode: req.LocationCode,
		Latitude:     req.Latitude,
		Longitude:    req.Longitude,
		Status:       db.LiveStreamStatusLive,
		IsPublic:     isPublic,
	}

	stream, err := h.Deps.Store.CreateLiveStream(goCtx, arg)
	if err != nil {
		// A concurrent request created a stream after the check above.
		if db.ErrorCode(err) == db.UniqueViolation {
			return responses.Conflict(ctx, "you already have an active live stream; use GET /livestreams/me/active to rejoin or end it")
		}
		h.Deps.Logger.PrintError(err, map[string]string{
			"error":   err.Error(),
			"message": "failed to create live stream",
		})
		return responses.ServerError(ctx, err)
	}

	// Set user live status in Redis
	if h.Deps.RedisClient != nil {
		if err := SetUserLiveStatus(goCtx, h.Deps.RedisClient.Client, hostID, stream.ID, isPublic); err != nil {
			h.Deps.Logger.PrintError(err, map[string]string{
				"error":     err.Error(),
				"host_id":   hostID,
				"stream_id": stream.ID,
				"message":   "failed to set user live status in Redis",
			})
			// Don't fail the request, just log the error
		}

		// Invalidate the live-users cache so this new stream appears immediately.
		invalidateLiveUsersCache(goCtx, h.Deps.RedisClient.Client)
	}

	// Get host info for notification
	host, err := h.Deps.Store.GetUserByID(goCtx, hostID)
	hostName := fmt.Sprintf("%s %s", host.FirstName.String, host.LastName.String)
	hostImage := host.ImageUrl.String
	if hostName == " " {
		hostName = host.Username.String
	}

	if err != nil {
		h.Deps.Logger.PrintError(err, map[string]string{
			"error":   err.Error(),
			"message": "failed to get host info for notification",
		})
	} else {
		err = h.NotificationEnqueuer.EnqueueLiveStreamNotification(
			goCtx,
			stream.ID,
			hostID,
			hostName,
			fmt.Sprintf("%s started a livestream alert now!", hostName),
			req.Latitude,
			req.Longitude,
			alertType,
			alertRadius,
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

	var streamCredentials *StreamCredentials
	if h.Deps.GetStreamClient != nil {
		credentials, err := h.Deps.GetStreamClient.GenerateLiveStreamCredentials(goCtx, hostID, stream.ID, hostName, hostImage)
		if err != nil {
			h.Deps.Logger.PrintError(err, map[string]string{
				"error":   err.Error(),
				"message": "failed to generate GetStream credentials",
			})
		} else {
			// _, err = h.Deps.GetStreamClient.CreateLiveStream(goCtx, hostID, stream.ID)
			// if err != nil {
			// 	return responses.ServerError(ctx, fmt.Errorf("failed to create getstream call: %w", err))
			// }

			streamCredentials = &StreamCredentials{
				UserToken: credentials.UserToken,
				UserID:    credentials.UserID,
				CallID:    credentials.CallID,
				CallType:  credentials.CallType,
			}
		}
	} else {
		// For testing environments where GetStream is not available,
		// provide mock credentials to allow tests to continue
		streamCredentials = &StreamCredentials{
			UserToken: "mock-host-token-for-testing",
			UserID:    hostID,
			CallID:    stream.StreamID,
			CallType:  "default",
		}
		h.Deps.Logger.PrintWarn("GetStream not configured - using mock credentials", map[string]string{
			"stream_id": stream.ID,
			"warning":   "Set GET_STREAM_API_KEY and GET_STREAM_API_SECRET in environment for production",
		})
	}

	incidentId, _ := helpers.GenerateULID()
	_, err = h.Deps.Store.CreateIncidentResponseSettings(goCtx, db.CreateIncidentResponseSettingsParams{
		ID:         incidentId.String(),
		SourceType: db.IncidentSourceTypeLivestream,
		SourceID:   stream.ID,
		AuthorID:   stream.HostID,
	})
	if err != nil {
		h.Deps.Logger.PrintError(err, map[string]string{
			"error":   err.Error(),
			"message": "error creating incident response settings",
		})
	}

	response := LiveStreamResponse{
		ID:                stream.ID,
		HostID:            stream.HostID,
		StreamID:          stream.StreamID,
		RoomID:            stream.RoomID,
		Status:            stream.Status,
		LocationCode:      stream.LocationCode,
		Latitude:          req.Latitude,
		Longitude:         req.Longitude,
		ViewerCount:       stream.ViewerCount,
		TotalViews:        stream.TotalViews,
		PeakViewerCount:   stream.PeakViewerCount,
		CommentCount:      stream.CommentCount,
		StreamCredentials: streamCredentials,
		CreatedAt:         stream.CreatedAt,
		UpdatedAt:         stream.UpdatedAt,
	}

	return responses.OKResponse(ctx, response, "live stream created successfully")
}
