package auth

import (
	"context"

	"github.com/gofiber/fiber/v3"
	"github.com/witpeek/helpers/constants"
	"github.com/witpeek/helpers/responses"
	tokenizer "github.com/witpeek/internal/auth_token"
	"github.com/witpeek/internal/middleware"
	"github.com/witpeek/internal/tokens"
)

// LogoutHandler handles user logout and cleans up device tokens
// @Summary User logout
// @Description Logout user and deactivate all registered devices
// @Tags auth
// @Accept json
// @Produce json
// @Success 200 {object} LogoutResponse "Logout successful"
// @Security BearerAuth
// @Router /auth/logout [post]
func (h *Handler) LogoutHandler(ctx fiber.Ctx) error {
	accessTokenPayload := ctx.Locals(middleware.AuthorizationPayloadKey).(*tokenizer.Payload)
	userID := accessTokenPayload.Sub

	goCtx, cancel := context.WithTimeout(ctx.Context(), constants.DefaultContextTimeout)
	defer cancel()

	// Deactivate all devices for this user (if notification service is available)
	if h.NotificationHandler != nil {
		err := h.NotificationHandler.DeactivateUserDevices(goCtx, userID)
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

	// Logout signs the user out of every device, so revoke all refresh tokens
	// too; otherwise a copied refresh token could keep minting access tokens.
	if h.Deps.RedisClient != nil {
		if err := tokens.RevokeAllRefreshTokensForUser(h.Deps.RedisClient, userID); err != nil {
			h.Deps.Logger.PrintError(err, map[string]string{
				"user_id": userID,
				"action":  "logout_revoke_refresh_tokens",
			})
		}
	}

	return responses.OKResponse(ctx, LogoutResponse{
		Message: "Logout successful",
	})
}
