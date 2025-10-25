package auth

import (
	"context"

	"github.com/gofiber/fiber/v2"
	"github.com/witpeek/helpers/constants"
	"github.com/witpeek/helpers/responses"
	tokenizer "github.com/witpeek/internal/auth_token"
	"github.com/witpeek/internal/middleware"
)

// LogoutHandler handles user logout and cleans up device tokens
// @Summary User logout
// @Description Logout user and deactivate all registered devices
// @Tags auth
// @Accept json
// @Produce json
// @Success 200 {object} responses.SuccessResponse "Logout successful"
// @Failure 401 {object} responses.ErrorResponse "Unauthorized"
// @Failure 500 {object} responses.ErrorResponse "Internal server error"
// @Security BearerAuth
// @Router /auth/logout [post]
func (h *Handler) LogoutHandler(ctx *fiber.Ctx) error {
	// Get user ID from JWT middleware
	accessTokenPayload := ctx.Locals(middleware.AuthorizationPayloadKey).(*tokenizer.Payload)
	userID := accessTokenPayload.Sub

	goCtx, cancel := context.WithTimeout(context.Background(), constants.DefaultContextTimeout)
	defer cancel()

	// Deactivate all devices for this user (if notification service is available)
	if h.NotificationService != nil {
		err := h.NotificationService.DeactivateUserDevices(goCtx, userID)
		if err != nil {
			h.Deps.Logger.PrintError(err, map[string]string{
				"user_id": userID,
				"action":  "logout_cleanup_devices",
			})
			// Don't fail logout if device cleanup fails - log and continue
			h.Deps.Logger.PrintInfo("Device cleanup failed during logout, but continuing with logout", map[string]string{
				"user_id": userID,
				"error":   err.Error(),
			})
		}
	} else {
		h.Deps.Logger.PrintWarn("Notification service not available during logout - skipping device cleanup", map[string]string{
			"user_id": userID,
		})
	}

	return responses.OKResponse(ctx, map[string]string{
		"message": "Logout successful",
	})
}
