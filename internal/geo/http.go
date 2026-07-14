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
// endpoint. It returns the ISO 3166-1 country code and ISO 3166-2 subdivision
// code (e.g. "US-TX") that the current feed bucketing relies on.
const DefaultGeocoderBaseURL = "https://api.bigdatacloud.net/data/reverse-geocode-client"

// coordCachePrecision controls how coordinates are rounded before being used
// as a cache key. Two decimals is ~1.1km, which is well within a state so
// nearby requests share a cache entry without changing which state they map to.
const coordCachePrecision = "%.2f"

// notFoundSentinel is stored in the cache for coordinates that don't resolve to
// a country (e.g. the ocean) so repeated lookups don't keep hitting the API.
const notFoundSentinel = "__NF__"

// geoCacheTTL is how long a resolved coordinate stays cached. State boundaries
// never move, so this can be long.
const geoCacheTTL = 30 * 24 * time.Hour

// HTTPGeocoder is a ReverseGeocoder that resolves coordinates via an HTTP
// reverse-geocoding API instead of an in-memory boundary dataset. This keeps
// the process memory footprint tiny (important on small instances) while
// preserving the same country/state output. Results are cached in Redis keyed
// by rounded coordinates when a client is provided.
type HTTPGeocoder struct {
	baseURL string
	client  *http.Client
	redis   *redis.Client // optional; nil disables caching
}

// NewHTTPGeocoder builds a geocoder against baseURL (falls back to
// DefaultGeocoderBaseURL when empty). Pass a Redis client to enable caching, or
// nil to call the API on every request.
func NewHTTPGeocoder(baseURL string, redisClient *redis.Client) *HTTPGeocoder {
	if strings.TrimSpace(baseURL) == "" {
		baseURL = DefaultGeocoderBaseURL
	}
	return &HTTPGeocoder{
		baseURL: baseURL,
		client:  &http.Client{Timeout: 5 * time.Second},
		redis:   redisClient,
	}
}

// bigDataCloudResponse is the subset of the provider payload we use.
type bigDataCloudResponse struct {
	CountryCode              string `json:"countryCode"`
	PrincipalSubdivision     string `json:"principalSubdivision"`
	PrincipalSubdivisionCode string `json:"principalSubdivisionCode"`
}

func geoCacheKey(latitude, longitude float64) string {
	return fmt.Sprintf("geo:rev:"+coordCachePrecision+":"+coordCachePrecision, latitude, longitude)
}

func (g *HTTPGeocoder) ReverseGeocode(latitude, longitude float64) (Location, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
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
			g.writeCache(ctx, key, notFoundSentinel)
			return Location{}, ErrLocationNotFound
		}
		// Network / provider failure: don't cache, let the caller fall back.
		return Location{}, err
	}

	if payload, mErr := json.Marshal(loc); mErr == nil {
		g.writeCache(ctx, key, string(payload))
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

func (g *HTTPGeocoder) writeCache(ctx context.Context, key, value string) {
	if g.redis == nil {
		return
	}
	g.redis.Set(ctx, key, value, geoCacheTTL)
}
