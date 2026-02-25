package livestream

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/witpeek/helpers/constants"
	"github.com/witpeek/helpers/responses"
	db "github.com/witpeek/internal/db/sqlc"
)

// GetStream webhook event types
const (
	EventCallEnded       = "call.ended"
	EventCallLive        = "call.live_started"
	EventCallMemberAdded = "call.member_added"
	EventCallMemberLeft  = "call.member_left"
)

// GetStreamWebhookPayload represents the webhook payload from GetStream
type GetStreamWebhookPayload struct {
	Type       string                 `json:"type"`
	Call       WebhookCall            `json:"call"`
	CallCID    string                 `json:"call_cid"`
	User       WebhookUser            `json:"user,omitempty"`
	Members    []WebhookMember        `json:"members,omitempty"`
	CreatedAt  time.Time              `json:"created_at"`
	ReceivedAt time.Time              `json:"received_at"`
	Custom     map[string]interface{} `json:"custom,omitempty"`
	UserID     string                 `json:"user_id,omitempty"`
}

type WebhookCall struct {
	ID        string                 `json:"id"`
	Type      string                 `json:"type"`
	CreatedAt time.Time              `json:"created_at"`
	UpdatedAt time.Time              `json:"updated_at"`
	Custom    map[string]interface{} `json:"custom,omitempty"`
}

type WebhookUser struct {
	ID   string `json:"id"`
	Name string `json:"name,omitempty"`
	Role string `json:"role,omitempty"`
}

type WebhookMember struct {
	UserID    string    `json:"user_id"`
	Role      string    `json:"role,omitempty"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// HandleStreamStartedWebhook handles when a stream goes live
// @Summary GetStream Webhook - Stream Started
// @Description Webhook called by GetStream when a livestream starts
// @Tags livestreams-webhooks
// @Accept json
// @Produce json
// @Param X-Signature header string true "GetStream signature"
// @Param body body GetStreamWebhookPayload true "Webhook payload"
// @Success 200 {object} map[string]string
// @Router /livestreams/webhooks/stream-started [post]
func (h *Handler) HandleStreamStartedWebhook(ctx *fiber.Ctx) error {
	// Verify webhook signature
	if !h.verifyGetStreamSignature(ctx) {
		h.Deps.Logger.PrintWarn("Invalid GetStream webhook signature", map[string]string{
			"action": "webhook_stream_started",
		})
		return responses.BadRequest(ctx, fmt.Errorf("invalid signature"))
	}

	var payload GetStreamWebhookPayload
	if err := ctx.BodyParser(&payload); err != nil {
		return responses.BadRequest(ctx, err)
	}

	goCtx, cancel := context.WithTimeout(context.Background(), constants.DefaultContextTimeout)
	defer cancel()

	// Extract stream ID from call ID (format: "livestream:stream_xxx")
	streamID := payload.Call.ID

	// Get stream from database
	stream, err := h.Deps.Store.GetLiveStreamByStreamID(goCtx, streamID)
	if err != nil {
		h.Deps.Logger.PrintError(err, map[string]string{
			"error":     err.Error(),
			"stream_id": streamID,
			"action":    "webhook_get_stream",
		})
		return responses.NotFound(ctx, "stream not found")
	}

	// Update status to live if not already
	if stream.Status != db.LiveStreamStatusLive {
		err = h.Deps.Store.UpdateLiveStreamStatus(goCtx, db.UpdateLiveStreamStatusParams{
			ID:     stream.ID,
			Status: db.LiveStreamStatusLive,
		})
		if err != nil {
			h.Deps.Logger.PrintError(err, map[string]string{
				"error":     err.Error(),
				"stream_id": stream.ID,
				"action":    "webhook_update_status_live",
			})
		} else {
			h.Deps.Logger.PrintInfo("Stream marked as live via webhook", map[string]string{
				"stream_id": stream.ID,
				"call_id":   streamID,
			})
		}
	}

	return responses.OKResponse(ctx, map[string]string{
		"status": "processed",
	})
}

// HandleStreamEndedWebhook handles when a stream ends
// @Summary GetStream Webhook - Stream Ended
// @Description Webhook called by GetStream when a livestream ends
// @Tags livestreams-webhooks
// @Accept json
// @Produce json
// @Param X-Signature header string true "GetStream signature"
// @Param body body GetStreamWebhookPayload true "Webhook payload"
// @Success 200 {object} map[string]string
// @Router /livestreams/webhooks/stream-ended [post]
func (h *Handler) HandleStreamEndedWebhook(ctx *fiber.Ctx) error {

	if !h.verifyGetStreamSignature(ctx) {
		h.Deps.Logger.PrintWarn("Invalid GetStream webhook signature", map[string]string{
			"action": "webhook_stream_ended",
		})
		return responses.BadRequest(ctx, fmt.Errorf("invalid signature"))
	}

	//TODO: remove this when done with debugging viewer left webhooks, we want to see the raw payload to understand why webhooks are not working as expected
	// Get raw body
	rawBody := ctx.Body()

	// TODO: Remove this too
	// Log raw JSON payload
	h.Deps.Logger.PrintInfo("Raw GetStream Stream End webhook payload", map[string]string{
		"action":  "webhook_stream_end_raw_payload",
		"payload": string(rawBody),
	})

	var payload GetStreamWebhookPayload
	if err := ctx.BodyParser(&payload); err != nil {
		return responses.BadRequest(ctx, err)
	}

	h.Deps.Logger.PrintInfo("Processing stream ended webhook", map[string]string{
		"call_cid": payload.CallCID,
		"user_id":  payload.User.ID,
		"payload":  fmt.Sprintf("%+v\n", payload),
	})

	userID := payload.User.ID
	streamPrefixedID := payload.CallCID

	// Extract stream ID from CallCID
	parts := strings.Split(streamPrefixedID, ":")
	streamID := parts[len(parts)-1]

	// Skip DB call if IDs are empty
	if streamID == "" || userID == "" {
		h.Deps.Logger.PrintError(fmt.Errorf("missing streamID or userID"), map[string]string{
			"stream_id": streamID,
			"user_id":   userID,
			"action":    "webhook_stream_ended_validation",
		})
		return responses.OKResponse(ctx, map[string]string{
			"status": "skipped_empty_ids",
		})
	}

	goCtx, cancel := context.WithTimeout(context.Background(), constants.DefaultContextTimeout)
	defer cancel()

	stream, err := h.Deps.Store.GetLiveStreamByStreamID(goCtx, streamID)
	if err != nil {
		h.Deps.Logger.PrintError(err, map[string]string{
			"error":     err.Error(),
			"stream_id": streamID,
			"action":    "webhook_get_stream_for_end",
		})
		return responses.NotFound(ctx, "stream not found")
	}

	// Update status to ended if not already
	if stream.Status != db.LiveStreamStatusEnded && stream.Status != db.LiveStreamStatusCancelled {
		err = h.Deps.Store.UpdateLiveStreamStatus(goCtx, db.UpdateLiveStreamStatusParams{
			ID:     stream.ID,
			Status: db.LiveStreamStatusEnded,
		})
		if err != nil {
			h.Deps.Logger.PrintError(err, map[string]string{
				"error":     err.Error(),
				"stream_id": stream.ID,
				"action":    "webhook_update_status_ended",
			})
		} else {
			h.Deps.Logger.PrintInfo("Stream marked as ended via webhook", map[string]string{
				"stream_id": stream.ID,
				"call_id":   streamID,
				"reason":    "getstream_call_ended",
			})
		}

		// Remove user live status from Redis
		if h.Deps.RedisClient != nil {
			if err := RemoveUserLiveStatus(goCtx, h.Deps.RedisClient.Client, stream.HostID); err != nil {
				h.Deps.Logger.PrintError(err, map[string]string{
					"error":     err.Error(),
					"host_id":   stream.HostID,
					"stream_id": stream.ID,
					"action":    "webhook_remove_user_live_status",
				})
			}
		}
	}

	return responses.OKResponse(ctx, map[string]string{
		"status": "processed",
	})
}

// HandleViewerJoinedWebhook handles when a viewer joins
// @Summary GetStream Webhook - Viewer Joined
// @Description Webhook called by GetStream when a viewer joins
// @Tags livestreams-webhooks
// @Accept json
// @Produce json
// @Param X-Signature header string true "GetStream signature"
// @Param body body GetStreamWebhookPayload true "Webhook payload"
// @Success 200 {object} map[string]string
// @Router /livestreams/webhooks/viewer-joined [post]
func (h *Handler) HandleViewerJoinedWebhook(ctx *fiber.Ctx) error {
	// Verify webhook signature
	if !h.verifyGetStreamSignature(ctx) {
		h.Deps.Logger.PrintWarn("Invalid GetStream webhook signature", map[string]string{
			"action": "webhook_viewer_joined",
		})
		return responses.BadRequest(ctx, fmt.Errorf("invalid signature"))
	}

	//TODO: remove this when done with debugging viewer left webhooks, we want to see the raw payload to understand why webhooks are not working as expected
	// Get raw body
	rawBody := ctx.Body()

	// TODO: Remove this too
	// Log raw JSON payload
	h.Deps.Logger.PrintInfo("Raw GetStream User Joined webhook payload", map[string]string{
		"action":  "webhook_viewer_joined_raw_payload",
		"payload": string(rawBody),
	})

	var payload GetStreamWebhookPayload
	if err := ctx.BodyParser(&payload); err != nil {
		return responses.BadRequest(ctx, err)
	}

	h.Deps.Logger.PrintInfo("Viewer joined stream via GetStream", map[string]string{
		"call_id": payload.Call.ID,
		"user_id": payload.User.ID,
		"payload": fmt.Sprintf("%+v\n", payload),
	})

	// The join endpoint already handles viewer tracking,
	return responses.OKResponse(ctx, map[string]string{
		"status": "processed",
	})
}

// HandleViewerLeftWebhook handles when a viewer leaves
// @Summary GetStream Webhook - Viewer Left
// @Description Webhook called by GetStream when a viewer leaves
// @Tags livestreams-webhooks
// @Accept json
// @Produce json
// @Param X-Signature header string true "GetStream signature"
// @Param body body GetStreamWebhookPayload true "Webhook payload"
// @Success 200 {object} map[string]string
// @Router /livestreams/webhooks/viewer-left [post]
func (h *Handler) HandleViewerLeftWebhook(ctx *fiber.Ctx) error {
	// Verify webhook signature
	if !h.verifyGetStreamSignature(ctx) {
		h.Deps.Logger.PrintWarn("Invalid GetStream webhook signature", map[string]string{
			"action": "webhook_viewer_left",
		})
		return responses.BadRequest(ctx, fmt.Errorf("invalid signature"))
	}
	//TODO: remove this when done with debugging viewer left webhooks, we want to see the raw payload to understand why viewer left webhooks are not working as expected in production
	// Get raw body
	rawBody := ctx.Body()

	// TODO: Remove this too
	// Log raw JSON payload
	h.Deps.Logger.PrintInfo("Raw GetStream webhook payload", map[string]string{
		"action":  "webhook_viewer_left_raw_payload",
		"payload": string(rawBody),
	})

	var payload GetStreamWebhookPayload
	if err := ctx.BodyParser(&payload); err != nil {
		return responses.BadRequest(ctx, err)
	}

	h.Deps.Logger.PrintInfo("Processing viewer left webhook", map[string]string{
		"call_cid": payload.CallCID,
		"user_id":  payload.User.ID,
		"payload":  fmt.Sprintf("%+v\n", payload),
	})

	userID := payload.User.ID
	streamPrefixedID := payload.CallCID

	// Extract stream ID from CallCID
	parts := strings.Split(streamPrefixedID, ":")
	streamID := parts[len(parts)-1]

	// Check if either ID is empty
	if streamID == "" || userID == "" {
		h.Deps.Logger.PrintError(fmt.Errorf("missing streamID or userID"), map[string]string{
			"stream_id": streamID,
			"user_id":   userID,
			"action":    "webhook_viewer_left_validation",
		})
		// Just return OK, we don’t want to fail the webhook
		return responses.OKResponse(ctx, map[string]string{
			"status": "skipped_empty_ids",
		})
	}

	goCtx, cancel := context.WithTimeout(context.Background(), constants.DefaultContextTimeout)
	defer cancel()

	// Get stream from database
	stream, err := h.Deps.Store.GetLiveStreamByStreamID(goCtx, streamID)
	if err != nil {
		h.Deps.Logger.PrintError(err, map[string]string{
			"error":     err.Error(),
			"stream_id": streamID,
			"action":    "webhook_get_stream_for_viewer_left",
		})
		return responses.NotFound(ctx, "stream not found")
	}

	// Update viewer metrics (handles abrupt disconnections)
	err = h.Deps.Store.DecrementLiveStreamViewerCount(goCtx, stream.ID)
	if err != nil {
		h.Deps.Logger.PrintError(err, map[string]string{
			"error":     err.Error(),
			"stream_id": stream.ID,
			"user_id":   userID,
			"action":    "webhook_decrement_viewer_count",
		})
	}

	h.Deps.Logger.PrintInfo("Viewer left stream via webhook", map[string]string{
		"stream_id": stream.ID,
		"user_id":   userID,
	})

	return responses.OKResponse(ctx, map[string]string{
		"status": "processed",
	})
}

// verifyGetStreamSignature verifies the webhook signature from GetStream
func (h *Handler) verifyGetStreamSignature(ctx *fiber.Ctx) bool {
	signature := ctx.Get("X-Signature")
	if signature == "" {
		// Also check for lowercase header
		signature = ctx.Get("x-signature")
	}

	// If no GetStream client configured, skip verification (for development)
	if h.Deps.GetStreamClient == nil {
		h.Deps.Logger.PrintWarn("GetStream not configured, skipping webhook signature verification", nil)
		return true
	}

	// If no signature provided, reject
	if signature == "" {
		return false
	}

	// Get the raw body
	body := ctx.Body()

	// Generate expected signature using HMAC-SHA256
	// GetStream signs webhooks with the API secret
	mac := hmac.New(sha256.New, []byte(h.Deps.Config.GetStreamAPISecret))
	mac.Write(body)
	expectedSignature := hex.EncodeToString(mac.Sum(nil))

	// Compare signatures
	return hmac.Equal([]byte(signature), []byte(expectedSignature))
}
