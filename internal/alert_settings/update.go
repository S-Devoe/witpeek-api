package alertsettings

import (
	"context"
	"errors"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/witpeek/helpers/constants"
	"github.com/witpeek/helpers/responses"
	"github.com/witpeek/helpers/validations"
	"github.com/witpeek/helpers/validator"
	redisx "github.com/witpeek/infra/redis"
	tokenizer "github.com/witpeek/internal/auth_token"
	db "github.com/witpeek/internal/db/sqlc"
	"github.com/witpeek/internal/middleware"
)

// @Summary Update alert settings
// @Description Updates the alert settings for the logged-in user
// @Tags alert-settings
// @Accept json
// @Produce json
// @Param body body UpdateAlertSettingsRequest true "Fields to update"
// @Success 200 {object} AlertSettingsResponse
// @Security BearerAuth
// @Router /alert-settings [patch]
func (h *Handler) UpdateAlertSettingsHandler(c *fiber.Ctx) error {
	accessTokenPayload := c.Locals(middleware.AuthorizationPayloadKey).(*tokenizer.Payload)
	userID := accessTokenPayload.Sub

	var req UpdateAlertSettingsRequest
	if err := validations.ReadJSON(c, &req); err != nil {
		return responses.BadRequest(c, err)
	}

	v := validator.New()
	validateUpdateAlertSettings(v, &req)
	if !v.Valid() {
		return responses.ValidationFailed(c, v.Errors)
	}

	goCtx, cancel := context.WithTimeout(c.Context(), constants.DefaultContextTimeout)
	defer cancel()

	// Build update params
	params := db.UpdateAlertSettingsParams{
		UserID: userID,
	}

	if req.AlertType != nil {
		params.AlertType = db.NullAlertType{
			AlertType: db.AlertType(*req.AlertType),
			Valid:     true,
		}
	}

	if req.AlertRadius != nil {
		unit := "meters"
		if req.RadiusUnit != nil {
			unit = *req.RadiusUnit
		}
		radiusInMeters := convertRadiusToMeters(*req.AlertRadius, unit)
		params.AlertRadius = pgtype.Float8{Float64: radiusInMeters, Valid: true}
	}

	if req.Latitude != nil {
		params.Latitude = pgtype.Float8{Float64: *req.Latitude, Valid: true}
	}
	if req.Longitude != nil {
		params.Longitude = pgtype.Float8{Float64: *req.Longitude, Valid: true}
	}

	settings, err := h.Deps.Store.UpdateAlertSettings(goCtx, params)
	if err != nil {
		if errors.Is(err, db.ErrRecordNotFound) {
			return responses.NotFound(c, "Alert settings not found. Please create them first.")
		}
		h.Deps.Logger.PrintError(err, map[string]string{
			"error":   err.Error(),
			"message": "failed to update alert settings",
		})
		return responses.ServerError(c, err)
	}

	// If location was updated, sync with user's location (and derived codes).
	if req.Latitude != nil && req.Longitude != nil {
		countryCode, stateCode := h.geocodeCodes(*req.Latitude, *req.Longitude)
		err = h.Deps.Store.UpdateUserLocation(goCtx, db.UpdateUserLocationParams{
			ID:          userID,
			Latitude:    *req.Latitude,
			Longitude:   *req.Longitude,
			CountryCode: countryCode,
			StateCode:   stateCode,
		})
		if err != nil {
			h.Deps.Logger.PrintError(err, map[string]string{
				"error":   err.Error(),
				"message": "failed to sync user location with alert settings",
			})
		}
	}

	// Invalidate caches
	if h.Deps.RedisClient != nil {
		h.Deps.RedisClient.Client.Del(goCtx, redisx.UserProfileKey(userID))
		h.Deps.RedisClient.Client.Del(goCtx, redisx.AlertSettingsKey(userID))
		// Invalidate viewer-specific caches
		redisx.InvalidatePatternKeys(goCtx, h.Deps.RedisClient.Client, redisx.UserProfileViewerPattern(userID))
	}

	return responses.OKResponse(c, AlertSettingsResponse{
		ID:          settings.ID,
		UserID:      settings.UserID,
		AlertType:   settings.AlertType,
		AlertRadius: settings.AlertRadius,
		Latitude:    settings.Latitude,
		Longitude:   settings.Longitude,
		CreatedAt:   settings.CreatedAt,
		UpdatedAt:   settings.UpdatedAt,
	})
}
