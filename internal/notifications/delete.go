package notifications

import (
	"context"

	"github.com/gofiber/fiber/v3"
	"github.com/witpeek/helpers/constants"
	"github.com/witpeek/helpers/responses"
	tokenizer "github.com/witpeek/internal/auth_token"
	db "github.com/witpeek/internal/db/sqlc"
	"github.com/witpeek/internal/middleware"
)

// @Summary Deactivate device token
// @Description Deactivates one of the logged-in user's device tokens (logout, uninstall, etc.). Requires a Bearer
// @Description token; tokens registered to other users return 404.
// @Tags notifications
// @Accept json
// @Produce json
// @Param deviceToken path string true "Device token to deactivate"
// @Success 200 {object} responses.Envelope{data=notifications.DeleteDeviceTokenResponse} "Device deactivated successfully"
// @Failure 401 {object} responses.ErrorResponse "Missing or invalid token"
// @Failure 404 {object} responses.ErrorResponse "No such device for this user"
// @Security BearerAuth
// @Router /notifications/deactivate-device/{deviceToken} [delete]
func (h *NotificationHandler) DeactivateDeviceHandler(ctx fiber.Ctx) error {
	deviceToken := ctx.Params("deviceToken")
	if deviceToken == "" {
		return responses.BadRequest(ctx, fiber.NewError(400, "deviceToken is required"))
	}

	goCtx, cancel := context.WithTimeout(context.Background(), constants.DefaultContextTimeout)
	defer cancel()

	payload, ok := ctx.Locals(middleware.AuthorizationPayloadKey).(*tokenizer.Payload)
	if !ok || payload == nil {
		return responses.AuthRequired(ctx)
	}

	// Only the owner of a device token may deactivate it.
	affected, err := h.Deps.Store.DeactivateUserDeviceToken(goCtx, db.DeactivateUserDeviceTokenParams{
		DeviceToken: deviceToken,
		UserID:      payload.Sub,
	})
	if err != nil {
		h.Deps.Logger.PrintError(err, map[string]string{
			"user_id": payload.Sub,
			"action":  "deactivate_device",
		})
		return responses.ServerError(ctx, err)
	}
	if affected == 0 {
		return responses.NotFound(ctx, "device not found")
	}
	if err := h.invalidateUserDeviceCache(goCtx, payload.Sub); err != nil {
		h.Deps.Logger.PrintError(err, map[string]string{
			"user_id": payload.Sub,
			"action":  "invalidate_device_cache",
		})
	}

	return responses.OKResponse(ctx, DeleteDeviceTokenResponse{
		Message: "Device deactivated successfully",
	})
}
