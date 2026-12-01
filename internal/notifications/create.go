package notifications

import (
	"context"

	"github.com/gofiber/fiber/v3"
	"github.com/witpeek/helpers/constants"
	"github.com/witpeek/helpers/responses"
	"github.com/witpeek/helpers/validations"
	"github.com/witpeek/helpers/validator"
	tokenizer "github.com/witpeek/internal/auth_token"
	"github.com/witpeek/internal/middleware"
)

// @Summary Register device token
// @Description Registers a device token for push notifications for the logged-in user. Requires a Bearer token:
// @Description the device is always bound to the token's user, and any userId in the body is ignored (kept only so
// @Description older app versions aren't rejected).
// @Tags notifications
// @Accept json
// @Produce json
// @Param device body RegisterDeviceRequest true "Device registration data"
// @Success 200 {object} responses.Envelope{data=notifications.RegisterDeviceResponse} "Device registered successfully"
// @Failure 401 {object} responses.ErrorResponse "Missing or invalid token"
// @Failure 422 {object} responses.ErrorResponse "Validation failed"
// @Security BearerAuth
// @Router /notifications/register-device [post]
func (h *NotificationHandler) RegisterDeviceHandler(ctx fiber.Ctx) error {
	var req RegisterDeviceRequest

	if err := validations.ReadJSON(ctx, &req); err != nil {
		return responses.BadRequest(ctx, err)
	}

	payload, ok := ctx.Locals(middleware.AuthorizationPayloadKey).(*tokenizer.Payload)
	if !ok || payload == nil {
		return responses.AuthRequired(ctx)
	}
	req.UserID = payload.Sub

	v := validator.New()
	validateRegisterDeviceRequest(v, &req)
	if !v.Valid() {
		return responses.ValidationFailed(ctx, v.Errors)
	}

	goCtx, cancel := context.WithTimeout(context.Background(), constants.DefaultContextTimeout)
	defer cancel()

	registration := DeviceRegistration{
		UserID:      req.UserID,
		DeviceToken: req.DeviceToken,
		DeviceType:  req.DeviceType,
		DeviceName:  req.DeviceName,
		AppVersion:  req.AppVersion,
		OSVersion:   req.OSVersion,
		DeviceID:    req.DeviceID,
	}

	err := h.RegisterDevice(goCtx, registration)
	if err != nil {
		h.Deps.Logger.PrintError(err, map[string]string{
			"user_id":      req.UserID,
			"device_token": req.DeviceToken,
			"action":       "register_device",
		})
		return responses.ServerError(ctx, err)
	}

	return responses.OKResponse(ctx, &RegisterDeviceResponse{
		Message: "Device registered successfully",
	})
}
