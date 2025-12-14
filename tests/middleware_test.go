package tests

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/stretchr/testify/require"
	tokenizer "github.com/witpeek/internal/auth_token"
	"github.com/witpeek/internal/middleware"
)

func setupMiddlewareTestApp(t *testing.T) (*fiber.App, tokenizer.Maker) {
	secret := "12345678901234567890123456789012"
	maker, err := tokenizer.NewJWTMaker(secret)
	require.NoError(t, err)

	app := fiber.New()

	// Protected route
	app.Get("/protected", middleware.AuthMiddleware(maker), func(c *fiber.Ctx) error {
		payload := c.Locals(middleware.AuthorizationPayloadKey).(*tokenizer.Payload)
		return c.JSON(fiber.Map{
			"user_id": payload.Sub,
		})
	})

	return app, maker
}

func TestAuthMiddleware(t *testing.T) {
	t.Run("success - valid token", func(t *testing.T) {
		app, maker := setupMiddlewareTestApp(t)

		userID := RandomULID()
		token, _, err := maker.CreateToken(userID, time.Hour)
		require.NoError(t, err)

		req := httptest.NewRequest(http.MethodGet, "/protected", nil)
		req.Header.Set("Authorization", "Bearer "+token)

		resp, err := app.Test(req)
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, resp.StatusCode)

		var result map[string]string
		err = json.NewDecoder(resp.Body).Decode(&result)
		require.NoError(t, err)
		require.Equal(t, userID, result["user_id"])
	})

	t.Run("fail - missing authorization header", func(t *testing.T) {
		app, _ := setupMiddlewareTestApp(t)

		req := httptest.NewRequest(http.MethodGet, "/protected", nil)
		// No Authorization header

		resp, err := app.Test(req)
		require.NoError(t, err)
		require.Equal(t, http.StatusUnauthorized, resp.StatusCode)

		var result map[string]interface{}
		err = json.NewDecoder(resp.Body).Decode(&result)
		require.NoError(t, err)
		require.Contains(t, result["message"], "missing authorization header")
	})

	t.Run("fail - invalid authorization header format (no Bearer)", func(t *testing.T) {
		app, maker := setupMiddlewareTestApp(t)

		userID := RandomULID()
		token, _, err := maker.CreateToken(userID, time.Hour)
		require.NoError(t, err)

		req := httptest.NewRequest(http.MethodGet, "/protected", nil)
		req.Header.Set("Authorization", token) // Missing "Bearer " prefix

		resp, err := app.Test(req)
		require.NoError(t, err)
		require.Equal(t, http.StatusUnauthorized, resp.StatusCode)
	})

	t.Run("fail - invalid authorization header format (wrong prefix)", func(t *testing.T) {
		app, maker := setupMiddlewareTestApp(t)

		userID := RandomULID()
		token, _, err := maker.CreateToken(userID, time.Hour)
		require.NoError(t, err)

		req := httptest.NewRequest(http.MethodGet, "/protected", nil)
		req.Header.Set("Authorization", "Basic "+token)

		resp, err := app.Test(req)
		require.NoError(t, err)
		require.Equal(t, http.StatusUnauthorized, resp.StatusCode)
	})

	t.Run("fail - expired token", func(t *testing.T) {
		app, maker := setupMiddlewareTestApp(t)

		userID := RandomULID()
		token, _, err := maker.CreateToken(userID, -time.Hour) // Already expired
		require.NoError(t, err)

		req := httptest.NewRequest(http.MethodGet, "/protected", nil)
		req.Header.Set("Authorization", "Bearer "+token)

		resp, err := app.Test(req)
		require.NoError(t, err)
		require.Equal(t, http.StatusUnauthorized, resp.StatusCode)
	})

	t.Run("fail - invalid token", func(t *testing.T) {
		app, _ := setupMiddlewareTestApp(t)

		req := httptest.NewRequest(http.MethodGet, "/protected", nil)
		req.Header.Set("Authorization", "Bearer invalid.token.here")

		resp, err := app.Test(req)
		require.NoError(t, err)
		require.Equal(t, http.StatusUnauthorized, resp.StatusCode)
	})

	t.Run("fail - token from different secret", func(t *testing.T) {
		app, _ := setupMiddlewareTestApp(t)

		// Create token with a different maker (different secret)
		differentSecret := "abcdefghijklmnopqrstuvwxyz123456"
		differentMaker, err := tokenizer.NewJWTMaker(differentSecret)
		require.NoError(t, err)

		userID := RandomULID()
		token, _, err := differentMaker.CreateToken(userID, time.Hour)
		require.NoError(t, err)

		req := httptest.NewRequest(http.MethodGet, "/protected", nil)
		req.Header.Set("Authorization", "Bearer "+token)

		resp, err := app.Test(req)
		require.NoError(t, err)
		require.Equal(t, http.StatusUnauthorized, resp.StatusCode)
	})

	t.Run("fail - empty token after Bearer", func(t *testing.T) {
		app, _ := setupMiddlewareTestApp(t)

		req := httptest.NewRequest(http.MethodGet, "/protected", nil)
		req.Header.Set("Authorization", "Bearer ")

		resp, err := app.Test(req)
		require.NoError(t, err)
		require.Equal(t, http.StatusUnauthorized, resp.StatusCode)
	})
}

func TestAuthorizationPayloadKey(t *testing.T) {
	t.Run("payload is stored in context", func(t *testing.T) {
		secret := "12345678901234567890123456789012"
		maker, err := tokenizer.NewJWTMaker(secret)
		require.NoError(t, err)

		app := fiber.New()

		var storedPayload *tokenizer.Payload

		app.Get("/check-payload", middleware.AuthMiddleware(maker), func(c *fiber.Ctx) error {
			payload, ok := c.Locals(middleware.AuthorizationPayloadKey).(*tokenizer.Payload)
			if !ok {
				return c.SendStatus(http.StatusInternalServerError)
			}
			storedPayload = payload
			return c.SendStatus(http.StatusOK)
		})

		userID := RandomULID()
		token, originalPayload, err := maker.CreateToken(userID, time.Hour)
		require.NoError(t, err)

		req := httptest.NewRequest(http.MethodGet, "/check-payload", nil)
		req.Header.Set("Authorization", "Bearer "+token)

		resp, err := app.Test(req)
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, resp.StatusCode)

		// Verify stored payload matches original
		require.NotNil(t, storedPayload)
		require.Equal(t, originalPayload.Sub, storedPayload.Sub)
		require.Equal(t, originalPayload.ID.String(), storedPayload.ID.String())
	})
}
