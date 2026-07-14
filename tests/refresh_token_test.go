package tests

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/witpeek/internal/auth"
	"github.com/witpeek/internal/tokens"
)

// TestRefreshTokenHandler exercises the refresh endpoint end-to-end against
// Redis: an expired access token must still be accepted (it only carries the
// user id), and the refresh token must be single-use (rotated on every call).
func TestRefreshTokenHandler(t *testing.T) {
	t.Run("expired access token is accepted and tokens are rotated", func(t *testing.T) {
		ts := NewTestSuite(t)
		defer ts.Cleanup()
		ts.RequireRedis()

		userID := RandomULID()

		// The access token is expired — the exact case that used to fail.
		expiredAccessToken, _, err := ts.TokenMaker.CreateToken(userID, -time.Hour)
		require.NoError(t, err)

		deps := ts.GetDeps()
		deps.Config.RefreshTokenTTL = 24 * time.Hour
		deps.Config.AccessTokenTTL = time.Hour

		// Seed a valid refresh token for the user.
		refreshToken, err := tokens.CreateRefreshToken(ts.RedisClient, userID, deps.Config.RefreshTokenTTL)
		require.NoError(t, err)

		handler := auth.NewHandler(deps)
		ts.App.Post("/auth/refresh-token", handler.RefreshTokenHandler)

		resp := ts.MakeRequest(http.MethodPost, "/auth/refresh-token", auth.RefreshTokenRequest{
			AccessToken:  expiredAccessToken,
			RefreshToken: refreshToken.Token,
		})

		require.Equal(t, http.StatusOK, resp.Code)

		var body struct {
			Data auth.RefreshTokenResponse `json:"data"`
		}
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&body))
		require.NotEmpty(t, body.Data.AccessToken)
		require.NotEmpty(t, body.Data.RefreshToken)
		require.NotEqual(t, refreshToken.Token, body.Data.RefreshToken, "a new refresh token must be issued")

		// The freshly minted access token must be valid (not expired).
		payload, err := ts.TokenMaker.VerifyToken(body.Data.AccessToken)
		require.NoError(t, err)
		require.Equal(t, userID, payload.Sub)
	})

	t.Run("a refresh token cannot be used twice", func(t *testing.T) {
		ts := NewTestSuite(t)
		defer ts.Cleanup()
		ts.RequireRedis()

		userID := RandomULID()
		expiredAccessToken, _, err := ts.TokenMaker.CreateToken(userID, -time.Hour)
		require.NoError(t, err)

		deps := ts.GetDeps()
		deps.Config.RefreshTokenTTL = 24 * time.Hour
		deps.Config.AccessTokenTTL = time.Hour

		refreshToken, err := tokens.CreateRefreshToken(ts.RedisClient, userID, deps.Config.RefreshTokenTTL)
		require.NoError(t, err)

		handler := auth.NewHandler(deps)
		ts.App.Post("/auth/refresh-token", handler.RefreshTokenHandler)

		reqBody := auth.RefreshTokenRequest{
			AccessToken:  expiredAccessToken,
			RefreshToken: refreshToken.Token,
		}

		// First use succeeds.
		first := ts.MakeRequest(http.MethodPost, "/auth/refresh-token", reqBody)
		require.Equal(t, http.StatusOK, first.Code)

		// Replaying the same (now-rotated) refresh token must be rejected.
		second := ts.MakeRequest(http.MethodPost, "/auth/refresh-token", reqBody)
		require.Equal(t, http.StatusUnauthorized, second.Code)
	})
}
