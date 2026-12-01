package livestream

import (
	"context"
	"errors"
	"fmt"

	"github.com/gofiber/fiber/v3"
	"github.com/witpeek/helpers"
	"github.com/witpeek/helpers/constants"
	"github.com/witpeek/helpers/responses"
	db "github.com/witpeek/internal/db/sqlc"
	"github.com/witpeek/internal/middleware"
)

// MyActiveLiveStreamResponse is the host's ongoing stream with fresh host
// credentials, so the app can rejoin it (to continue or end it).
type MyActiveLiveStreamResponse struct {
	LiveStreamResponse
	IsPrivate bool `json:"isPrivate" example:"false"`
}

// GetMyActiveLiveStreamHandler returns the caller's ongoing live stream.
// @Summary Get my ongoing live stream
// @Description Returns the live stream the logged-in user is still hosting (status live or scheduled), with fresh
// @Description host credentials so the app can rejoin it after leaving, crashing or losing connection, then continue
// @Description streaming or end it with POST /livestreams/{streamId}/end. Creating a new stream fails with 409
// @Description while one is ongoing, so call this first when that happens. Returns 404 when there is no ongoing stream.
// @Tags livestreams
// @Produce json
// @Security BearerAuth
// @Success 200 {object} responses.Envelope{data=livestream.MyActiveLiveStreamResponse} "Ongoing stream with fresh host credentials (streamCredentials)"
// @Failure 401 {object} responses.ErrorResponse "Missing or invalid token"
// @Failure 404 {object} responses.ErrorResponse "No ongoing live stream"
// @Router /livestreams/me/active [get]
func (h *Handler) GetMyActiveLiveStreamHandler(ctx fiber.Ctx) error {
	hostID, ok := getUserIDFromContext(ctx.Locals(middleware.AuthorizationPayloadKey))
	if !ok {
		return responses.AuthRequired(ctx)
	}

	goCtx, cancel := context.WithTimeout(ctx.Context(), constants.DefaultContextTimeout)
	defer cancel()

	stream, err := h.Deps.Store.GetActiveLiveStreamByHostID(goCtx, hostID)
	if err != nil {
		if errors.Is(err, db.ErrRecordNotFound) {
			return responses.NotFound(ctx, "you have no ongoing live stream")
		}
		return responses.ServerError(ctx, err)
	}

	host, err := h.Deps.Store.GetUserByID(goCtx, hostID)
	if err != nil {
		return responses.ServerError(ctx, err)
	}
	hostName := fmt.Sprintf("%s %s", host.FirstName.String, host.LastName.String)
	if hostName == " " {
		hostName = host.Username.String
	}

	// Make sure the stream shows as live again for the host's profile/search
	// (the Redis marker can be lost, e.g. when it expired or was never set).
	if h.Deps.RedisClient != nil && stream.Status == db.LiveStreamStatusLive {
		if err := SetUserLiveStatus(goCtx, h.Deps.RedisClient.Client, hostID, stream.ID, stream.IsPublic); err != nil {
			h.Deps.Logger.PrintError(err, map[string]string{
				"host_id":   hostID,
				"stream_id": stream.ID,
				"action":    "restore_user_live_status",
			})
		}
	}

	var creds *StreamCredentials
	if h.Deps.GetStreamClient != nil {
		c, err := h.Deps.GetStreamClient.GenerateLiveStreamCredentials(goCtx, hostID, stream.ID, hostName, host.ImageUrl.String)
		if err != nil {
			h.Deps.Logger.PrintError(err, map[string]string{
				"host_id":   hostID,
				"stream_id": stream.ID,
				"action":    "generate_rejoin_credentials",
			})
			return responses.ServerError(ctx, errors.New("failed to generate stream credentials"))
		}
		creds = &StreamCredentials{
			UserToken: c.UserToken,
			UserID:    c.UserID,
			CallID:    c.CallID,
			CallType:  c.CallType,
		}
	} else {
		// Same mock credentials as create in environments without GetStream.
		creds = &StreamCredentials{
			UserToken: "mock-host-token-for-testing",
			UserID:    hostID,
			CallID:    stream.StreamID,
			CallType:  "default",
		}
	}

	return responses.OKResponse(ctx, MyActiveLiveStreamResponse{
		LiveStreamResponse: LiveStreamResponse{
			ID:                stream.ID,
			HostID:            stream.HostID,
			StreamID:          stream.StreamID,
			RoomID:            stream.RoomID,
			Status:            stream.Status,
			ActualStartTime:   helpers.PGTimestamptzToTimeOrNil(stream.ActualStartTime),
			LocationCode:      stream.LocationCode,
			Latitude:          stream.Latitude,
			Longitude:         stream.Longitude,
			ViewerCount:       stream.ViewerCount,
			TotalViews:        stream.TotalViews,
			PeakViewerCount:   stream.PeakViewerCount,
			CommentCount:      stream.CommentCount,
			StreamCredentials: creds,
			CreatedAt:         stream.CreatedAt,
			UpdatedAt:         stream.UpdatedAt,
		},
		IsPrivate: !stream.IsPublic,
	})
}
