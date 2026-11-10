package auth

import (
	"context"
	"fmt"

	"github.com/gofiber/fiber/v3"
	"github.com/witpeek/helpers"
	"github.com/witpeek/helpers/constants"
	"github.com/witpeek/helpers/responses"

	db "github.com/witpeek/internal/db/sqlc"
	"github.com/witpeek/internal/notifications"
	"github.com/witpeek/internal/tokens"
	"github.com/witpeek/internal/users"
)

// completeLogin registers the device (if sent) in the background, issues the
// access/refresh token pair and writes the LoginResponse. Shared by every
// sign-in method (email OTP, Google, Apple).
func (h *Handler) completeLogin(ctx fiber.Ctx, user users.UserResponseWithLocation, deviceInfo *notifications.RegisterDeviceRequestNoUserID) error {
	if deviceInfo != nil {
		h.Deps.BackgroundRoutine(func() {
			bgCtx, cancel := context.WithTimeout(context.Background(), constants.DefaultContextTimeout)
			defer cancel()
			id, err := helpers.GenerateULID()
			if err != nil {
				h.Deps.Logger.PrintError(err, map[string]string{
					"user_id":      user.ID,
					"device_token": deviceInfo.DeviceToken,
					"action":       "generate_ulid_for_device_registration",
					"message":      "Error generating ULID for device registration after login",
				})
				return
			}
			_, err = h.Deps.Store.RegisterDeviceToken(bgCtx, db.RegisterDeviceTokenParams{
				ID:          id.String(),
				UserID:      user.ID,
				DeviceToken: deviceInfo.DeviceToken,
				DeviceType:  deviceInfo.DeviceType,
				DeviceID:    helpers.StringToPGText(deviceInfo.DeviceID),
				DeviceName:  helpers.StringToPGText(deviceInfo.DeviceName),
				AppVersion:  helpers.StringToPGText(deviceInfo.AppVersion),
				OsVersion:   helpers.StringToPGText(deviceInfo.OSVersion),
			})
			if err != nil {
				h.Deps.Logger.PrintError(err, map[string]string{
					"user_id":      user.ID,
					"device_token": deviceInfo.DeviceToken,
					"action":       "register_device_after_login",
					"message":      "Error registering device after login",
				})
			}
		})
	}

	aToken, _, err := h.Deps.TokenMaker.CreateToken(user.ID, h.Deps.Config.AccessTokenTTL)
	if err != nil {
		h.Deps.Logger.PrintError(err, map[string]string{
			"error":   err.Error(),
			"message": fmt.Sprintf("Error creating access token for user %s", user.ID),
		})
		return responses.ServerError(ctx, err)
	}

	refreshToken, err := tokens.CreateRefreshToken(h.Deps.RedisClient, user.ID, h.Deps.Config.RefreshTokenTTL)
	if err != nil {
		h.Deps.Logger.PrintError(err, map[string]string{
			"error":   err.Error(),
			"message": fmt.Sprintf("Error creating refresh token for user %s", user.ID),
		})
		return responses.ServerError(ctx, err)
	}

	return responses.OKResponse(ctx, &LoginResponse{
		AccessToken:  aToken,
		RefreshToken: refreshToken.Token,
		User:         user,
	})
}
