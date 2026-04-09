package alertsettings

import (
	"strings"
	"time"

	"github.com/witpeek/helpers/validator"
	db "github.com/witpeek/internal/db/sqlc"
)

type CreateAlertSettingsRequest struct {
	AlertType   string  `json:"alertType" example:"public or private"`
	AlertRadius float64 `json:"alertRadius" example:"10000"`
	RadiusUnit  string  `json:"radiusUnit" example:"meters, miles, or kilometers"`
	Latitude    float64 `json:"latitude" example:"40.730610"`
	Longitude   float64 `json:"longitude" example:"-73.935242"`
}

type UpdateAlertSettingsRequest struct {
	AlertType   *string  `json:"alertType,omitempty" example:"public or private"`
	AlertRadius *float64 `json:"alertRadius,omitempty" example:"10000"`
	RadiusUnit  *string  `json:"radiusUnit,omitempty" example:"meters, miles, or kilometers"`
	Latitude    *float64 `json:"latitude,omitempty" example:"40.730610"`
	Longitude   *float64 `json:"longitude,omitempty" example:"-73.935242"`
}

type AlertSettingsResponse struct {
	ID          string       `json:"id"`
	UserID      string       `json:"userId"`
	AlertType   db.AlertType `json:"alertType"`
	AlertRadius float64      `json:"alertRadius"`
	Latitude    float64      `json:"latitude"`
	Longitude   float64      `json:"longitude"`
	CreatedAt   time.Time    `json:"createdAt"`
	UpdatedAt   time.Time    `json:"updatedAt"`
}

func validateCreateAlertSettings(v *validator.Validator, req *CreateAlertSettingsRequest) {
	validTypes := map[string]bool{"public": true, "private": true}
	if _, ok := validTypes[req.AlertType]; !ok {
		v.Check(false, "alertType must be 'public' or 'private'")
	}
	v.Check(req.AlertRadius > 0, "alertRadius must be greater than 0")
	v.Check(req.Latitude >= -90 && req.Latitude <= 90, "latitude must be between -90 and 90")
	v.Check(req.Longitude >= -180 && req.Longitude <= 180, "longitude must be between -180 and 180")

	unit := strings.ToLower(strings.TrimSpace(req.RadiusUnit))
	validUnits := map[string]bool{"meters": true, "miles": true, "kilometers": true}
	if _, ok := validUnits[unit]; !ok {
		v.Check(false, "radiusUnit must be 'meters', 'miles', or 'kilometers'")
	}
}

func validateUpdateAlertSettings(v *validator.Validator, req *UpdateAlertSettingsRequest) {
	if req.AlertType != nil {
		validTypes := map[string]bool{"public": true, "private": true}
		if _, ok := validTypes[*req.AlertType]; !ok {
			v.Check(false, "alertType must be 'public' or 'private'")
		}
	}
	if req.AlertRadius != nil {
		v.Check(*req.AlertRadius > 0, "alertRadius must be greater than 0")
	}
	if req.Latitude != nil {
		v.Check(*req.Latitude >= -90 && *req.Latitude <= 90, "latitude must be between -90 and 90")
	}
	if req.Longitude != nil {
		v.Check(*req.Longitude >= -180 && *req.Longitude <= 180, "longitude must be between -180 and 180")
	}
	if req.RadiusUnit != nil {
		unit := strings.ToLower(strings.TrimSpace(*req.RadiusUnit))
		validUnits := map[string]bool{"meters": true, "miles": true, "kilometers": true}
		if _, ok := validUnits[unit]; !ok {
			v.Check(false, "radiusUnit must be 'meters', 'miles', or 'kilometers'")
		}
	}

	// At least one field must be provided
	hasAny := req.AlertType != nil || req.AlertRadius != nil || req.Latitude != nil || req.Longitude != nil
	v.Check(hasAny, "at least one field must be provided for update")
}

// convertRadiusToMeters converts a radius value from the given unit to meters.
func convertRadiusToMeters(radius float64, unit string) float64 {
	switch strings.ToLower(strings.TrimSpace(unit)) {
	case "miles":
		return radius * 1609.344
	case "kilometers":
		return radius * 1000
	default: // "meters"
		return radius
	}
}
