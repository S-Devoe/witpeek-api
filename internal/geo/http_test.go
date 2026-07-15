package geo

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

// newStubProvider returns an httptest server that responds with the given raw
// JSON body for any request, plus a counter of how many times it was hit.
func newStubProvider(t *testing.T, body string, status int) (*httptest.Server, *int32) {
	t.Helper()
	var hits int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&hits, 1)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv, &hits
}

func TestHTTPGeocoder_ReverseGeocode(t *testing.T) {
	tests := []struct {
		name        string
		body        string
		status      int
		wantCountry string
		wantState   string
		wantErr     error
	}{
		{
			name:        "resolves state code",
			body:        `{"countryCode":"US","principalSubdivision":"Texas","principalSubdivisionCode":"US-TX"}`,
			status:      http.StatusOK,
			wantCountry: "US",
			wantState:   "US-TX",
		},
		{
			name:        "normalizes bare subdivision code",
			body:        `{"countryCode":"NG","principalSubdivision":"Lagos","principalSubdivisionCode":"LA"}`,
			status:      http.StatusOK,
			wantCountry: "NG",
			wantState:   "NG-LA",
		},
		{
			name:        "country without subdivision still resolves",
			body:        `{"countryCode":"US","principalSubdivision":"","principalSubdivisionCode":""}`,
			status:      http.StatusOK,
			wantCountry: "US",
			wantState:   "",
		},
		{
			name:    "empty country is not found",
			body:    `{"countryCode":"","principalSubdivision":"","principalSubdivisionCode":""}`,
			status:  http.StatusOK,
			wantErr: ErrLocationNotFound,
		},
		{
			name:    "non-200 is an error",
			body:    `{}`,
			status:  http.StatusInternalServerError,
			wantErr: nil, // any error, not ErrLocationNotFound
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv, _ := newStubProvider(t, tt.body, tt.status)
			g := NewHTTPGeocoder(srv.URL, "", nil)

			loc, err := g.ReverseGeocode(29.7604, -95.3698)

			if tt.status != http.StatusOK {
				if err == nil {
					t.Fatalf("expected an error for status %d, got none", tt.status)
				}
				return
			}
			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("expected error %v, got %v (loc %+v)", tt.wantErr, err, loc)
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

func TestHTTPGeocoder_DefaultsBaseURL(t *testing.T) {
	g := NewHTTPGeocoder("", "", nil)
	if g.baseURL != DefaultGeocoderBaseURL {
		t.Errorf("expected default base URL %q, got %q", DefaultGeocoderBaseURL, g.baseURL)
	}
}

func TestGeoCacheKey_RoundsCoordinates(t *testing.T) {
	// Two points ~10m apart must map to the same cache key so nearby lookups
	// reuse the cached state instead of hitting the API again.
	a := geoCacheKey(29.76041, -95.36982)
	b := geoCacheKey(29.76049, -95.36988)
	if a != b {
		t.Errorf("expected nearby coordinates to share a cache key: %q vs %q", a, b)
	}
}
