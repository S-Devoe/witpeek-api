package geo

import "errors"

// ErrLocationNotFound is returned when the given coordinates do not resolve to
// any known state/province (e.g. points in the ocean).
var ErrLocationNotFound = errors.New("geo: location not found")

// Location is the administrative area a coordinate falls in.
type Location struct {
	// CountryCode is the ISO 3166-1 alpha-2 country code, e.g. "US", "NG".
	CountryCode string
	// StateCode is the ISO 3166-2 subdivision code, e.g. "US-TX", "NG-LA".
	// It may be empty when the provider has no subdivision code for the area.
	StateCode string
	// StateName is the human-readable subdivision name, e.g. "Texas", "Lagos".
	StateName string
}

// ReverseGeocoder resolves coordinates to the country/state they fall in.
type ReverseGeocoder interface {
	ReverseGeocode(latitude, longitude float64) (Location, error)
}
