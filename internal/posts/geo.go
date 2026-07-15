package posts

import (
	"context"
	"strings"

	db "github.com/witpeek/internal/db/sqlc"
)

// resolveViewerFeedLocation returns the country/state codes used to bucket the
// feed for a viewer. The codes are derived server-side and stored on the user
// (populated whenever the app reports the user's location), so the client only
// needs to send the feed tag — no coordinates.
//
// For users who have a stored location point but no codes yet (e.g. accounts
// from before this feature shipped), it geocodes the point once and persists
// the result so later requests are a plain read. Returns ok=false when the
// viewer has no usable location at all.
func (h *PostHandler) resolveViewerFeedLocation(ctx context.Context, userID string) (countryCode, stateCode string, ok bool) {
	row, err := h.Deps.Store.GetUserFeedLocation(ctx, userID)
	if err != nil {
		return "", "", false
	}

	if row.CountryCode != "" {
		return row.CountryCode, row.StateCode, true
	}

	// Lazy backfill: the user has coordinates but no derived codes yet.
	if row.HasLocation && h.Deps.Geocoder != nil {
		loc, geoErr := h.Deps.Geocoder.ReverseGeocode(row.Latitude, row.Longitude)
		if geoErr == nil && loc.CountryCode != "" {
			if err := h.Deps.Store.UpdateUserGeoCodes(ctx, db.UpdateUserGeoCodesParams{
				ID:          userID,
				CountryCode: loc.CountryCode,
				StateCode:   loc.StateCode,
			}); err != nil {
				h.Deps.Logger.PrintError(err, map[string]string{
					"action":  "persist_viewer_geo_codes",
					"user_id": userID,
				})
			}
			return loc.CountryCode, loc.StateCode, true
		}
	}

	return "", "", false
}

// splitLocationCode derives country/state codes from an ISO code string. It is a
// fallback for when geocoding is unavailable at write time:
//
//	"US-TX" -> ("US", "US-TX")
//	"US"    -> ("US", "")
//	""      -> ("", "")
func splitLocationCode(code string) (countryCode, stateCode string) {
	code = strings.TrimSpace(code)
	if code == "" {
		return "", ""
	}
	if i := strings.Index(code, "-"); i > 0 {
		return code[:i], code
	}
	return code, ""
}
