package alertsettings

import (
	"github.com/witpeek/internal/deps"
)

type Handler struct {
	Deps *deps.Dependencies
}

func NewHandler(deps *deps.Dependencies) *Handler {
	return &Handler{
		Deps: deps,
	}
}

// geocodeCodes resolves coordinates to ISO country/state codes (e.g. US, US-TX)
// so the user's stored feed codes stay consistent with their location point.
// Returns empty strings when no geocoder is configured or the point can't be
// resolved.
func (h *Handler) geocodeCodes(latitude, longitude float64) (countryCode, stateCode string) {
	if h.Deps.Geocoder == nil {
		return "", ""
	}
	loc, err := h.Deps.Geocoder.ReverseGeocode(latitude, longitude)
	if err != nil {
		return "", ""
	}
	return loc.CountryCode, loc.StateCode
}
