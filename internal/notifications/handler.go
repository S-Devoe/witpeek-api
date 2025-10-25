package notifications

import (
	"context"
	"encoding/json"
	"strconv"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/witpeek/helpers/constants"
	"github.com/witpeek/helpers/responses"
	"github.com/witpeek/helpers/validator"
	tokenizer "github.com/witpeek/internal/auth_token"
	db "github.com/witpeek/internal/db/sqlc"
	"github.com/witpeek/internal/deps"
	"github.com/witpeek/internal/middleware"
)

// NotificationHandler handles notification HTTP endpoints
type NotificationHandler struct {
	Deps                *deps.Dependencies
	NotificationService *NotificationService
}

// RegisterDeviceRequest represents device registration request
type RegisterDeviceRequest struct {
	DeviceToken string `json:"device_token" validate:"required"`
	DeviceType  string `json:"device_type" validate:"required,oneof=ios android web"`
	DeviceName  string `json:"device_name"`
	AppVersion  string `json:"app_version"`
	OSVersion   string `json:"os_version"`
}

// GetNotificationsResponse represents the response for getting notifications
type GetNotificationsResponse struct {
	Results    []NotificationResponse `json:"results"`
	HasMore    bool                   `json:"hasMore"`
	NextCursor string                 `json:"nextCursor,omitempty"`
}

// NotificationResponse represents a notification in API responses
type NotificationResponse struct {
	ID               string                 `json:"id"`
	Title            string                 `json:"title"`
	Body             string                 `json:"body"`
	NotificationType string                 `json:"notification_type"`
	ReferenceID      *string                `json:"reference_id"`
	Data             map[string]interface{} `json:"data"`
	IsRead           bool                   `json:"is_read"`
	SentAt           *string                `json:"sent_at"`
	DeliveredAt      *string                `json:"delivered_at"`
	ReadAt           *string                `json:"read_at"`
	CreatedAt        string                 `json:"created_at"`
}

// NewNotificationHandler creates a new notification handler
func NewNotificationHandler(deps *deps.Dependencies, notificationService *NotificationService) *NotificationHandler {
	return &NotificationHandler{
		Deps:                deps,
		NotificationService: notificationService,
	}
}

// @Summary Register device token
// @Description Register a device token for push notifications
// @Tags notifications
// @Accept json
// @Produce json
// @Param device body RegisterDeviceRequest true "Device registration data"
// @Success 200 {object} responses.SuccessResponse "Device registered successfully"
// @Failure 400 {object} responses.ErrorResponse "Invalid request"
// @Failure 401 {object} responses.ErrorResponse "Unauthorized"
// @Security BearerAuth
// @Router /notifications/register-device [post]
func (h *NotificationHandler) RegisterDeviceHandler(ctx *fiber.Ctx) error {
	accessTokenPayload := ctx.Locals(middleware.AuthorizationPayloadKey).(*tokenizer.Payload)
	userID := accessTokenPayload.Sub

	var req RegisterDeviceRequest
	if err := ctx.BodyParser(&req); err != nil {
		return responses.BadRequest(ctx, err)
	}

	v := validator.New()
	validateRegisterDeviceRequest(v, req)
	if !v.Valid() {
		return responses.ValidationFailed(ctx, v.Errors)
	}

	goCtx, cancel := context.WithTimeout(context.Background(), constants.DefaultContextTimeout)
	defer cancel()

	registration := DeviceRegistration{
		UserID:      userID,
		DeviceToken: req.DeviceToken,
		DeviceType:  req.DeviceType,
		DeviceName:  req.DeviceName,
		AppVersion:  req.AppVersion,
		OSVersion:   req.OSVersion,
	}

	err := h.NotificationService.RegisterDevice(goCtx, registration)
	if err != nil {
		h.Deps.Logger.PrintError(err, map[string]string{
			"user_id":      userID,
			"device_token": req.DeviceToken,
			"action":       "register_device",
		})
		return responses.ServerError(ctx, err)
	}

	return responses.OKResponse(ctx, map[string]string{
		"message": "Device registered successfully",
	})
}

// @Summary Deactivate device token
// @Description Deactivate a device token (logout, uninstall, etc.)
// @Tags notifications
// @Accept json
// @Produce json
// @Param device_token path string true "Device token to deactivate"
// @Success 200 {object} responses.SuccessResponse "Device deactivated successfully"
// @Failure 400 {object} responses.ErrorResponse "Invalid request"
// @Failure 401 {object} responses.ErrorResponse "Unauthorized"
// @Security BearerAuth
// @Router /notifications/deactivate-device/{device_token} [delete]
func (h *NotificationHandler) DeactivateDeviceHandler(ctx *fiber.Ctx) error {
	deviceToken := ctx.Params("device_token")
	if deviceToken == "" {
		return responses.BadRequest(ctx, fiber.NewError(400, "device_token is required"))
	}

	goCtx, cancel := context.WithTimeout(context.Background(), constants.DefaultContextTimeout)
	defer cancel()

	err := h.NotificationService.DeactivateDevice(goCtx, deviceToken)
	if err != nil {
		h.Deps.Logger.PrintError(err, map[string]string{
			"device_token": deviceToken,
			"action":       "deactivate_device",
		})
		return responses.ServerError(ctx, err)
	}

	return responses.OKResponse(ctx, map[string]string{
		"message": "Device deactivated successfully",
	})
}

// @Summary Get user notifications
// @Description Get notifications for the authenticated user
// @Tags notifications
// @Accept json
// @Produce json
// @Param limit query int false "Number of notifications to return (default: 20)"
// @Param offset query int false "Number of notifications to skip (default: 0)"
// @Param unread_only query bool false "Get only unread notifications (default: false)"
// @Success 200 {object} GetNotificationsResponse "Notifications retrieved successfully"
// @Failure 401 {object} responses.ErrorResponse "Unauthorized"
// @Security BearerAuth
// @Router /notifications [get]
func (h *NotificationHandler) GetNotificationsHandler(ctx *fiber.Ctx) error {
	accessTokenPayload := ctx.Locals(middleware.AuthorizationPayloadKey).(*tokenizer.Payload)
	userID := accessTokenPayload.Sub

	// Parse query parameters
	limitStr := ctx.Query("limit", "20")
	offsetStr := ctx.Query("offset", "0")
	unreadOnlyStr := ctx.Query("unread_only", "false")

	limit, err := strconv.Atoi(limitStr)
	if err != nil || limit <= 0 || limit > 100 {
		limit = 20
	}

	offset, err := strconv.Atoi(offsetStr)
	if err != nil || offset < 0 {
		offset = 0
	}

	unreadOnly, err := strconv.ParseBool(unreadOnlyStr)
	if err != nil {
		unreadOnly = false
	}

	goCtx, cancel := context.WithTimeout(context.Background(), constants.DefaultContextTimeout)
	defer cancel()

	var notifications []db.Notification
	if unreadOnly {
		notifications, err = h.Deps.Store.GetUnreadNotifications(goCtx, db.GetUnreadNotificationsParams{
			UserID: userID,
			Limit:  int32(limit + 1), // Get one extra to check if there are more
			Offset: int32(offset),
		})
	} else {
		notifications, err = h.Deps.Store.GetUserNotifications(goCtx, db.GetUserNotificationsParams{
			UserID: userID,
			Limit:  int32(limit + 1), // Get one extra to check if there are more
			Offset: int32(offset),
		})
	}

	if err != nil {
		h.Deps.Logger.PrintError(err, map[string]string{
			"user_id": userID,
			"action":  "get_notifications",
		})
		return responses.ServerError(ctx, err)
	}

	// Check if there are more notifications
	hasMore := len(notifications) > limit
	if hasMore {
		notifications = notifications[:limit] // Remove the extra notification
	}

	// Convert to response format
	notificationResponses := make([]NotificationResponse, len(notifications))
	for i, notification := range notifications {
		var data map[string]interface{}
		if notification.Data != nil {
			json.Unmarshal(notification.Data, &data)
		}

		notificationResponses[i] = NotificationResponse{
			ID:               notification.ID,
			Title:            notification.Title,
			Body:             notification.Body,
			NotificationType: notification.NotificationType,
			ReferenceID:      pgTextToStringPtr(notification.ReferenceID),
			Data:             data,
			IsRead:           notification.IsRead,
			SentAt:           pgTimestampToStringPtr(notification.SentAt),
			DeliveredAt:      pgTimestampToStringPtr(notification.DeliveredAt),
			ReadAt:           pgTimestampToStringPtr(notification.ReadAt),
			CreatedAt:        notification.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
		}
	}

	// Calculate next cursor
	nextCursor := ""
	if hasMore && len(notificationResponses) > 0 {
		nextCursor = strconv.Itoa(offset + len(notificationResponses))
	}

	return responses.OKResponse(ctx, GetNotificationsResponse{
		Results:    notificationResponses,
		HasMore:    hasMore,
		NextCursor: nextCursor,
	})
}

// @Summary Mark notification as read
// @Description Mark a specific notification as read
// @Tags notifications
// @Accept json
// @Produce json
// @Param notification_id path string true "Notification ID"
// @Success 200 {object} responses.SuccessResponse "Notification marked as read"
// @Failure 400 {object} responses.ErrorResponse "Invalid request"
// @Failure 401 {object} responses.ErrorResponse "Unauthorized"
// @Security BearerAuth
// @Router /notifications/{notification_id}/read [patch]
func (h *NotificationHandler) MarkNotificationReadHandler(ctx *fiber.Ctx) error {
	notificationID := ctx.Params("notification_id")
	if notificationID == "" {
		return responses.BadRequest(ctx, fiber.NewError(400, "notification_id is required"))
	}

	goCtx, cancel := context.WithTimeout(context.Background(), constants.DefaultContextTimeout)
	defer cancel()

	err := h.Deps.Store.MarkNotificationRead(goCtx, notificationID)
	if err != nil {
		h.Deps.Logger.PrintError(err, map[string]string{
			"notification_id": notificationID,
			"action":          "mark_notification_read",
		})
		return responses.ServerError(ctx, err)
	}

	return responses.OKResponse(ctx, map[string]string{
		"message": "Notification marked as read",
	})
}

// Helper functions
func pgTextToStringPtr(pgText pgtype.Text) *string {
	if !pgText.Valid {
		return nil
	}
	return &pgText.String
}

func pgTimestampToStringPtr(pgTimestamp pgtype.Timestamptz) *string {
	if !pgTimestamp.Valid {
		return nil
	}
	str := pgTimestamp.Time.Format("2006-01-02T15:04:05Z07:00")
	return &str
}

// validateRegisterDeviceRequest validates device registration request
func validateRegisterDeviceRequest(v *validator.Validator, req RegisterDeviceRequest) {
	v.Check(req.DeviceToken != "", "device_token is required")
	v.Check(req.DeviceType != "", "device_type is required")
	v.Check(req.DeviceType == "ios" || req.DeviceType == "android" || req.DeviceType == "web", "device_type must be one of: ios, android, web")
}
