package geo

import (
	"errors"
	"sync"

	"github.com/sams96/rgeo"
)

// ErrLocationNotFound is returned when the given coordinates do not fall
// inside any known state/province boundary (e.g. points in the ocean).
var ErrLocationNotFound = errors.New("geo: location not found")

// Location is the administrative area a coordinate falls in.
type Location struct {
	// CountryCode is the ISO 3166-1 alpha-2 country code, e.g. "US", "NG".
	CountryCode string
	// StateCode is the ISO 3166-2 subdivision code, e.g. "US-TX", "NG-LA".
	// It may be empty when the dataset has no subdivision code for the area.
	StateCode string
	// StateName is the human-readable subdivision name, e.g. "Texas", "Lagos".
	StateName string
}

// ReverseGeocoder resolves coordinates to the country/state they fall in.
type ReverseGeocoder interface {
	ReverseGeocode(latitude, longitude float64) (Location, error)
}

// RgeoGeocoder is an offline ReverseGeocoder backed by the rgeo library and
// the Natural Earth 1:10m states/provinces dataset. The dataset is loaded
// lazily on first use because it takes a few seconds and a chunk of memory;
// call Warm at startup to pay that cost before the first request.
type RgeoGeocoder struct {
	once    sync.Once
	rg      *rgeo.Rgeo
	initErr error
}

func NewRgeoGeocoder() *RgeoGeocoder {
	return &RgeoGeocoder{}
}

// Warm loads the boundary dataset. Safe to call concurrently; only the first
// call does the work.
func (g *RgeoGeocoder) Warm() error {
	g.once.Do(func() {
		g.rg, g.initErr = rgeo.New(rgeo.Provinces10)
	})
	return g.initErr
}

func (g *RgeoGeocoder) ReverseGeocode(latitude, longitude float64) (Location, error) {
	if err := g.Warm(); err != nil {
		return Location{}, err
	}

	loc, err := g.rg.ReverseGeocode([]float64{longitude, latitude})
	if err != nil {
		if errors.Is(err, rgeo.ErrLocationNotFound) {
			return Location{}, ErrLocationNotFound
		}
		return Location{}, err
	}

	return Location{
		CountryCode: loc.CountryCode2,
		StateCode:   loc.ProvinceCode,
		StateName:   loc.Province,
	}, nil
}
