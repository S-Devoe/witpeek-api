package alertsettings

import (
	"context"

	"github.com/gofiber/fiber/v2"
	"github.com/witpeek/helpers"
	"github.com/witpeek/helpers/constants"
	"github.com/witpeek/helpers/responses"
	"github.com/witpeek/helpers/validations"
	"github.com/witpeek/helpers/validator"
	redisx "github.com/witpeek/infra/redis"
	tokenizer "github.com/witpeek/internal/auth_token"
	db "github.com/witpeek/internal/db/sqlc"
	"github.com/witpeek/internal/middleware"
)

// @Summary Create alert settings
// @Description Creates alert settings for the logged-in user. A user can only create this once.
// @Tags alert-settings
// @Accept json
// @Produce json
// @Param body body CreateAlertSettingsRequest true "Alert settings"
// @Success 201 {object} AlertSettingsResponse
// @Security BearerAuth
// @Router /alert-settings [post]
func (h *Handler) CreateAlertSettingsHandler(c *fiber.Ctx) error {
	accessTokenPayload := c.Locals(middleware.AuthorizationPayloadKey).(*tokenizer.Payload)
	userID := accessTokenPayload.Sub

	var req CreateAlertSettingsRequest
	if err := validations.ReadJSON(c, &req); err != nil {
		return responses.BadRequest(c, err)
	}

	v := validator.New()
	validateCreateAlertSettings(v, &req)
	if !v.Valid() {
		return responses.ValidationFailed(c, v.Errors)
	}

	goCtx, cancel := context.WithTimeout(c.Context(), constants.DefaultContextTimeout)
	defer cancel()

	// Check if user already has alert settings
	exists, err := h.Deps.Store.AlertSettingsExist(goCtx, userID)
	if err != nil {
		return responses.ServerError(c, err)
	}
	if exists {
		return responses.Conflict(c, "you already have alert settings, use the update endpoint to modify them")
	}

	id, err := helpers.GenerateULID()
	if err != nil {
		return responses.ServerError(c, err)
	}

	radiusInMeters := convertRadiusToMeters(req.AlertRadius, req.RadiusUnit)

	settings, err := h.Deps.Store.CreateAlertSettings(goCtx, db.CreateAlertSettingsParams{
		ID:          id.String(),
		UserID:      userID,
		AlertType:   db.AlertType(req.AlertType),
		AlertRadius: radiusInMeters,
		Latitude:    req.Latitude,
		Longitude:   req.Longitude,
	})
	if err != nil {
		h.Deps.Logger.PrintError(err, map[string]string{
			"error":   err.Error(),
			"message": "failed to create alert settings",
		})
		return responses.ServerError(c, err)
	}

	// Also update the user's location to match, keeping the derived country/
	// state codes (used by the posts feed) consistent with the point.
	alertCountryCode, alertStateCode := h.geocodeCodes(req.Latitude, req.Longitude)
	err = h.Deps.Store.UpdateUserLocation(goCtx, db.UpdateUserLocationParams{
		ID:          userID,
		Latitude:    req.Latitude,
		Longitude:   req.Longitude,
		CountryCode: alertCountryCode,
		StateCode:   alertStateCode,
	})
	if err != nil {
		h.Deps.Logger.PrintError(err, map[string]string{
			"error":   err.Error(),
			"message": "failed to sync user location with alert settings",
		})
	}

	// Invalidate caches
	if h.Deps.RedisClient != nil {
		h.Deps.RedisClient.Client.Del(goCtx, redisx.UserProfileKey(userID))
		h.Deps.RedisClient.Client.Del(goCtx, redisx.AlertSettingsKey(userID))
		redisx.InvalidatePatternKeys(goCtx, h.Deps.RedisClient.Client, redisx.UserProfileViewerPattern(userID))
	}

	return responses.CreatedResponse(c, AlertSettingsResponse{
		ID:          settings.ID,
		UserID:      settings.UserID,
		AlertType:   settings.AlertType,
		AlertRadius: settings.AlertRadius,
		Latitude:    settings.Latitude,
		Longitude:   settings.Longitude,
		CreatedAt:   settings.CreatedAt,
		UpdatedAt:   settings.UpdatedAt,
	}, "Alert settings created successfully")
}
