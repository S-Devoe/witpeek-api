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
// @Description Register a device token for push notifications
// @Tags notifications
// @Accept json
// @Produce json
// @Param device body RegisterDeviceRequest true "Device registration data"
// @Success 200 {object} RegisterDeviceResponse "Device registered successfully"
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
