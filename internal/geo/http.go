package geo

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

// DefaultGeocoderBaseURL is BigDataCloud's free, key-less reverse-geocoding
// endpoint. It works from browsers and dev machines but is unreliable from
// cloud/datacenter IPs (e.g. Render), so production should point
// GEOCODER_BASE_URL at the keyed server endpoint below and set GEOCODER_API_KEY:
//
//	GEOCODER_BASE_URL=https://api.bigdatacloud.net/data/reverse-geocode
//	GEOCODER_API_KEY=<free BigDataCloud key>
//
// Both endpoints return the same countryCode / principalSubdivisionCode fields.
const DefaultGeocoderBaseURL = "https://api.bigdatacloud.net/data/reverse-geocode-client"

// coordCachePrecision controls how coordinates are rounded before being used
// as a cache key. Two decimals is ~1.1km, which is well within a state so
// nearby requests share a cache entry without changing which state they map to.
const coordCachePrecision = "%.2f"

// notFoundSentinel is stored in the cache for coordinates that don't resolve to
// a country (e.g. the ocean) so repeated lookups don't keep hitting the API.
const notFoundSentinel = "__NF__"

const (
	// geoCacheTTL is how long a resolved coordinate stays cached. State
	// boundaries never move, so this can be long.
	geoCacheTTL = 30 * 24 * time.Hour
	// negativeCacheTTL is how long an unresolved ("not found") coordinate stays
	// cached. Kept short so a transient provider hiccup can't poison a location.
	negativeCacheTTL = 1 * time.Hour
)

// HTTPGeocoder is a ReverseGeocoder that resolves coordinates via an HTTP
// reverse-geocoding API instead of an in-memory boundary dataset. This keeps
// the process memory footprint tiny (important on small instances) while
// preserving the same country/state output. Results are cached in Redis keyed
// by rounded coordinates when a client is provided.
type HTTPGeocoder struct {
	baseURL string
	apiKey  string
	client  *http.Client
	redis   *redis.Client // optional; nil disables caching
}

// NewHTTPGeocoder builds a geocoder against baseURL (falls back to
// DefaultGeocoderBaseURL when empty). apiKey is appended as the `key` query
// param when non-empty (required by BigDataCloud's server endpoint). Pass a
// Redis client to enable caching, or nil to call the API on every request.
func NewHTTPGeocoder(baseURL, apiKey string, redisClient *redis.Client) *HTTPGeocoder {
	if strings.TrimSpace(baseURL) == "" {
		baseURL = DefaultGeocoderBaseURL
	}
	return &HTTPGeocoder{
		baseURL: baseURL,
		apiKey:  strings.TrimSpace(apiKey),
		client:  &http.Client{Timeout: 8 * time.Second},
		redis:   redisClient,
	}
}

// bigDataCloudResponse is the subset of the provider payload we use.
type bigDataCloudResponse struct {
	CountryCode              string `json:"countryCode"`
	PrincipalSubdivision     string `json:"principalSubdivision"`
	PrincipalSubdivisionCode string `json:"principalSubdivisionCode"`
}

// geoCacheKey is versioned so switching providers (e.g. to the keyed server
// endpoint) starts from a clean cache instead of reusing stale/poisoned entries.
func geoCacheKey(latitude, longitude float64) string {
	return fmt.Sprintf("geo:rev:v2:"+coordCachePrecision+":"+coordCachePrecision, latitude, longitude)
}

func (g *HTTPGeocoder) ReverseGeocode(latitude, longitude float64) (Location, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	key := geoCacheKey(latitude, longitude)

	if loc, found, isNF := g.readCache(ctx, key); found {
		if isNF {
			return Location{}, ErrLocationNotFound
		}
		return loc, nil
	}

	loc, err := g.fetch(ctx, latitude, longitude)
	if err != nil {
		if err == ErrLocationNotFound {
			g.writeCache(ctx, key, notFoundSentinel, negativeCacheTTL)
			return Location{}, ErrLocationNotFound
		}
		// Network / provider failure: don't cache, let the caller fall back.
		return Location{}, err
	}

	if payload, mErr := json.Marshal(loc); mErr == nil {
		g.writeCache(ctx, key, string(payload), geoCacheTTL)
	}
	return loc, nil
}

// fetch calls the reverse-geocoding API and maps the payload to a Location.
func (g *HTTPGeocoder) fetch(ctx context.Context, latitude, longitude float64) (Location, error) {
	endpoint := fmt.Sprintf("%s?latitude=%f&longitude=%f&localityLanguage=en",
		g.baseURL,
		latitude,
		longitude,
	)
	// BigDataCloud's server endpoint requires the key as a query param.
	if g.apiKey != "" {
		endpoint += "&key=" + url.QueryEscape(g.apiKey)
	}
	if _, err := url.Parse(endpoint); err != nil {
		return Location{}, fmt.Errorf("geo: invalid endpoint: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return Location{}, err
	}

	resp, err := g.client.Do(req)
	if err != nil {
		return Location{}, fmt.Errorf("geo: reverse geocode request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return Location{}, fmt.Errorf("geo: reverse geocode returned status %d", resp.StatusCode)
	}

	var body bigDataCloudResponse
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return Location{}, fmt.Errorf("geo: decoding reverse geocode response: %w", err)
	}

	// No country means the point isn't over land (ocean, invalid coords, ...).
	if strings.TrimSpace(body.CountryCode) == "" {
		return Location{}, ErrLocationNotFound
	}

	stateCode := strings.TrimSpace(body.PrincipalSubdivisionCode)
	// Some providers return a bare subdivision code without the country prefix;
	// normalize to the ISO 3166-2 "CC-SUB" shape the feed queries expect.
	if stateCode != "" && !strings.Contains(stateCode, "-") {
		stateCode = body.CountryCode + "-" + stateCode
	}

	return Location{
		CountryCode: body.CountryCode,
		StateCode:   stateCode,
		StateName:   strings.TrimSpace(body.PrincipalSubdivision),
	}, nil
}

// readCache returns (location, found, isNotFound). found is false on a miss or
// when caching is disabled.
func (g *HTTPGeocoder) readCache(ctx context.Context, key string) (Location, bool, bool) {
	if g.redis == nil {
		return Location{}, false, false
	}
	val, err := g.redis.Get(ctx, key).Result()
	if err != nil {
		return Location{}, false, false
	}
	if val == notFoundSentinel {
		return Location{}, true, true
	}
	var loc Location
	if err := json.Unmarshal([]byte(val), &loc); err != nil {
		return Location{}, false, false
	}
	return loc, true, false
}

func (g *HTTPGeocoder) writeCache(ctx context.Context, key, value string, ttl time.Duration) {
	if g.redis == nil {
		return
	}
	g.redis.Set(ctx, key, value, ttl)
}
