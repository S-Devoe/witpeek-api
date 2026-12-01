package tests

import (
	"net/http"
	"testing"

	"github.com/gofiber/fiber/v3"
	"github.com/stretchr/testify/require"
	"github.com/witpeek/internal/middleware"
)

func newRateLimitedApp(ts *TestSuite, otpMax, authMax int) {
	cfg := ts.Config
	cfg.LimiterEnabled = true
	cfg.RateLimitGlobalPerMin = 1000
	cfg.RateLimitAuthPerMin = authMax
	cfg.RateLimitOTPPerEmail = otpMax
	cfg.RateLimitIPHeaders = "CF-Connecting-IP,X-Forwarded-For"
	// In-memory counters so tests don't share state through Redis.
	limits := middleware.NewRateLimiters(cfg, nil)

	api := ts.App.Group("/api/v1", limits.Global)
	api.Use("/auth", limits.Auth)
	for _, p := range []string{"/auth/verify", "/auth/request-login-otp", "/auth/verify-login-otp"} {
		api.Use(p, limits.OTPByEmail)
	}
	ok := func(c fiber.Ctx) error { return c.SendStatus(http.StatusOK) }
	api.Post("/auth/verify", ok)
	api.Post("/auth/request-login-otp", ok)
	api.Post("/auth/verify-login-otp", ok)
}

func TestOTPRateLimitIsPerEmail(t *testing.T) {
	ts := NewTestSuite(t)
	defer ts.Cleanup()
	newRateLimitedApp(ts, 2, 1000)

	send := func(path, email string) int {
		return ts.MakeRequest(http.MethodPost, path, map[string]any{"email": email}).Code
	}
	require.Equal(t, http.StatusOK, send("/api/v1/auth/request-login-otp", "a@example.com"))
	require.Equal(t, http.StatusOK, send("/api/v1/auth/request-login-otp", "A@example.com"))
	require.Equal(t, http.StatusTooManyRequests, send("/api/v1/auth/request-login-otp", "a@example.com"))
	// Other addresses are unaffected.
	require.Equal(t, http.StatusOK, send("/api/v1/auth/request-login-otp", "b@example.com"))

	// /auth/verify-login-otp must be counted once per request, not also by
	// the /auth/verify prefix.
	require.Equal(t, http.StatusOK, send("/api/v1/auth/verify-login-otp", "c@example.com"))
	require.Equal(t, http.StatusOK, send("/api/v1/auth/verify-login-otp", "c@example.com"))
}

func TestAuthRateLimitIsPerClientIP(t *testing.T) {
	ts := NewTestSuite(t)
	defer ts.Cleanup()
	newRateLimitedApp(ts, 1000, 2)

	send := func(ip string) int {
		req, _ := http.NewRequest(http.MethodPost, "/api/v1/auth/request-login-otp", nil)
		req.Header.Set("X-Forwarded-For", ip+", 10.0.0.1")
		resp, err := ts.App.Test(req)
		require.NoError(t, err)
		return resp.StatusCode
	}
	require.Equal(t, http.StatusOK, send("203.0.113.1"))
	require.Equal(t, http.StatusOK, send("203.0.113.1"))
	require.Equal(t, http.StatusTooManyRequests, send("203.0.113.1"))
	require.Equal(t, http.StatusOK, send("203.0.113.2"))
}
