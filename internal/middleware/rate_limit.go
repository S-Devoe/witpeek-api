package middleware

import (
	"encoding/json"
	"net"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/limiter"
	"github.com/witpeek/config"
	"github.com/witpeek/helpers/responses"
	redisx "github.com/witpeek/infra/redis"
)

// ClientIP returns the caller's IP, preferring the configured proxy/CDN
// headers (first X-Forwarded-For entry) and falling back to the connection IP.
// Header values can be forged by clients that reach the app directly, so this
// is only used for rate limiting, never for authorization.
func ClientIP(c fiber.Ctx, headers []string) string {
	for _, h := range headers {
		v := strings.TrimSpace(c.Get(h))
		if v == "" {
			continue
		}
		if strings.EqualFold(h, fiber.HeaderXForwardedFor) {
			v, _, _ = strings.Cut(v, ",")
			v = strings.TrimSpace(v)
		}
		if ip := net.ParseIP(v); ip != nil {
			return ip.String()
		}
	}
	return c.IP()
}

func parseHeaderList(s string) []string {
	var out []string
	for _, h := range strings.Split(s, ",") {
		if h = strings.TrimSpace(h); h != "" {
			out = append(out, h)
		}
	}
	return out
}

func limitReached(c fiber.Ctx) error {
	return responses.RateLimitExceeded(c)
}

// RateLimiters holds the limiters applied by the router.
type RateLimiters struct {
	// Global applies to every API request, per client IP.
	Global fiber.Handler
	// Auth applies to the public /auth routes, per client IP.
	Auth fiber.Handler
	// OTPByEmail applies to routes that send or check an emailed OTP, per
	// email address in the request body, so one address can't be flooded with
	// codes or have its code guessed from many IPs.
	OTPByEmail fiber.Handler
}

// NewRateLimiters builds the API rate limiters. When disabled, every handler
// is a pass-through. Counters live in Redis when available so the limits hold
// across instances.
func NewRateLimiters(cfg config.Config, rc *redisx.RedisClient) RateLimiters {
	pass := func(c fiber.Ctx) error { return c.Next() }
	if !cfg.LimiterEnabled {
		return RateLimiters{Global: pass, Auth: pass, OTPByEmail: pass}
	}

	var storage fiber.Storage
	if rc != nil {
		storage = redisx.NewLimiterStorage(rc.Client, "ratelimit:")
	}
	headers := parseHeaderList(cfg.RateLimitIPHeaders)
	ipKey := func(c fiber.Ctx) string { return ClientIP(c, headers) }

	return RateLimiters{
		Global: limiter.New(limiter.Config{
			Max:          cfg.RateLimitGlobalPerMin,
			Expiration:   time.Minute,
			KeyGenerator: func(c fiber.Ctx) string { return "g:" + ipKey(c) },
			LimitReached: limitReached,
			Storage:      storage,
			// GetStream webhooks come from a few shared IPs and are signed.
			Next: func(c fiber.Ctx) bool {
				return strings.Contains(c.Path(), "/livestreams/webhooks/")
			},
		}),
		Auth: limiter.New(limiter.Config{
			Max:          cfg.RateLimitAuthPerMin,
			Expiration:   time.Minute,
			KeyGenerator: func(c fiber.Ctx) string { return "a:" + ipKey(c) },
			LimitReached: limitReached,
			Storage:      storage,
		}),
		OTPByEmail: limiter.New(limiter.Config{
			Max:        cfg.RateLimitOTPPerEmail,
			Expiration: 10 * time.Minute,
			KeyGenerator: func(c fiber.Ctx) string {
				var body struct {
					Email string `json:"email"`
				}
				if json.Unmarshal(c.Body(), &body) == nil && body.Email != "" {
					return "e:" + strings.ToLower(strings.TrimSpace(body.Email))
				}
				return "e-ip:" + ipKey(c)
			},
			LimitReached: limitReached,
			Storage:      storage,
		}),
	}
}
