package alertsettings

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/gofiber/fiber/v2"
	"github.com/witpeek/helpers/constants"
	"github.com/witpeek/helpers/responses"
	redisx "github.com/witpeek/infra/redis"
	tokenizer "github.com/witpeek/internal/auth_token"
	db "github.com/witpeek/internal/db/sqlc"
	"github.com/witpeek/internal/middleware"
)

// @Summary Get alert settings
// @Description Gets the alert settings for the logged-in user
// @Tags alert-settings
// @Produce json
// @Success 200 {object} AlertSettingsResponse
// @Security BearerAuth
// @Router /alert-settings [get]
func (h *Handler) GetAlertSettingsHandler(c *fiber.Ctx) error {
	accessTokenPayload := c.Locals(middleware.AuthorizationPayloadKey).(*tokenizer.Payload)
	userID := accessTokenPayload.Sub

	goCtx, cancel := context.WithTimeout(context.Background(), constants.DefaultContextTimeout)
	defer cancel()

	// Try cache first
	if h.Deps.RedisClient != nil {
		cacheKey := redisx.AlertSettingsKey(userID)
		cachedData, err := h.Deps.RedisClient.Client.Get(goCtx, cacheKey).Result()
		if err == nil {
			var cached AlertSettingsResponse
			if json.Unmarshal([]byte(cachedData), &cached) == nil {
				return responses.OKResponse(c, cached)
			}
		}
	}

	settings, err := h.Deps.Store.GetAlertSettingsByUserID(goCtx, userID)
	if err != nil {
		if errors.Is(err, db.ErrRecordNotFound) {
			return responses.NotFound(c, "You haven't set up alert settings yet")
		}
		return responses.ServerError(c, err)
	}

	resp := AlertSettingsResponse{
		ID:          settings.ID,
		UserID:      settings.UserID,
		AlertType:   settings.AlertType,
		AlertRadius: settings.AlertRadius,
		Latitude:    settings.Latitude,
		Longitude:   settings.Longitude,
		CreatedAt:   settings.CreatedAt,
		UpdatedAt:   settings.UpdatedAt,
	}

	// Cache the result
	if h.Deps.RedisClient != nil {
		cacheKey := redisx.AlertSettingsKey(userID)
		if jsonData, err := json.Marshal(resp); err == nil {
			h.Deps.RedisClient.Client.Set(goCtx, cacheKey, jsonData, redisx.OneHourCacheTTL)
		}
	}

	return responses.OKResponse(c, resp)
}
