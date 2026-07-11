package geo

import (
	"errors"
	"testing"
)

// TestRgeoGeocoder exercises the real boundary dataset: coordinates in Texas
// and Lagos must resolve to their ISO 3166-2 state codes, and a point in the
// middle of the Atlantic must not resolve at all. Loading the dataset takes a
// few seconds, so all cases share one geocoder and the test is skipped in
// -short mode.
func TestRgeoGeocoder(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping reverse-geocoder dataset test in short mode")
	}

	g := NewRgeoGeocoder()
	if err := g.Warm(); err != nil {
		t.Fatalf("failed to load boundary dataset: %v", err)
	}

	tests := []struct {
		name        string
		latitude    float64
		longitude   float64
		wantCountry string
		wantState   string
		wantErr     error
	}{
		{
			name:        "Houston Texas USA",
			latitude:    29.7604,
			longitude:   -95.3698,
			wantCountry: "US",
			wantState:   "US-TX",
		},
		{
			name:        "Dallas Texas USA",
			latitude:    32.7767,
			longitude:   -96.7970,
			wantCountry: "US",
			wantState:   "US-TX",
		},
		{
			name:        "New York City USA",
			latitude:    40.7128,
			longitude:   -74.0060,
			wantCountry: "US",
			wantState:   "US-NY",
		},
		{
			name:        "Ikeja Lagos Nigeria",
			latitude:    6.6018,
			longitude:   3.3515,
			wantCountry: "NG",
			wantState:   "NG-LA",
		},
		{
			name:      "Middle of the Atlantic",
			latitude:  0,
			longitude: -30,
			wantErr:   ErrLocationNotFound,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			loc, err := g.ReverseGeocode(tt.latitude, tt.longitude)
			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("expected error %v, got %v (location %+v)", tt.wantErr, err, loc)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if loc.CountryCode != tt.wantCountry {
				t.Errorf("country: got %q, want %q", loc.CountryCode, tt.wantCountry)
			}
			if loc.StateCode != tt.wantState {
				t.Errorf("state: got %q, want %q", loc.StateCode, tt.wantState)
			}
		})
	}
}
