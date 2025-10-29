package notifications

import (
	"context"

	"github.com/gofiber/fiber/v2"
	"github.com/witpeek/helpers/constants"
	"github.com/witpeek/helpers/responses"
)

// @Summary Deactivate device token
// @Description Deactivate a device token (logout, uninstall, etc.)
// @Tags notifications
// @Accept json
// @Produce json
// @Param deviceToken path string true "Device token to deactivate"
// @Success 200 {object} DeleteDeviceTokenResponse "Device deactivated successfully"
// @Security BearerAuth
// @Router /notifications/deactivate-device/{deviceToken} [delete]
func (h *NotificationHandler) DeactivateDeviceHandler(ctx *fiber.Ctx) error {
	deviceToken := ctx.Params("deviceToken")
	if deviceToken == "" {
		return responses.BadRequest(ctx, fiber.NewError(400, "deviceToken is required"))
	}

	goCtx, cancel := context.WithTimeout(context.Background(), constants.DefaultContextTimeout)
	defer cancel()

	err := h.DeactivateDevice(goCtx, deviceToken)
	if err != nil {
		h.Deps.Logger.PrintError(err, map[string]string{
			"device_token": deviceToken,
			"action":       "deactivate_device",
		})
		return responses.ServerError(ctx, err)
	}

	return responses.OKResponse(ctx, DeleteDeviceTokenResponse{
		Message: "Device deactivated successfully",
	})
}
