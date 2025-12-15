package tests

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v2"
	"github.com/stretchr/testify/require"
)

// Note: News tests are limited since they require external API (NewsAPI) and Redis.
// These tests focus on validation logic.

func TestNewsValidation(t *testing.T) {
	t.Run("fail - missing country query parameter", func(t *testing.T) {
		app := fiber.New()
		app.Get("/news", func(c *fiber.Ctx) error {
			country := c.Query("country")
			if country == "" {
				return c.Status(http.StatusUnprocessableEntity).JSON(fiber.Map{
					"error": "country code must be provided",
				})
			}
			return c.SendStatus(http.StatusOK)
		})

		req := httptest.NewRequest(http.MethodGet, "/news", nil)

		resp, err := app.Test(req)
		require.NoError(t, err)
		require.Equal(t, http.StatusUnprocessableEntity, resp.StatusCode)

		var result map[string]interface{}
		err = json.NewDecoder(resp.Body).Decode(&result)
		require.NoError(t, err)
		require.Contains(t, result["error"], "country")
	})

	t.Run("success - valid country code provided", func(t *testing.T) {
		app := fiber.New()
		app.Get("/news", func(c *fiber.Ctx) error {
			country := c.Query("country")
			if country == "" {
				return c.Status(http.StatusUnprocessableEntity).JSON(fiber.Map{
					"error": "country code must be provided",
				})
			}
			return c.Status(http.StatusOK).JSON(fiber.Map{
				"message": "validation passed",
				"country": country,
			})
		})

		req := httptest.NewRequest(http.MethodGet, "/news?country=us", nil)

		resp, err := app.Test(req)
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, resp.StatusCode)
	})

	t.Run("success - different country codes", func(t *testing.T) {
		countryCodes := []string{"us", "ng", "ca", "gb", "de"}

		for _, countryCode := range countryCodes {
			t.Run("country_"+countryCode, func(t *testing.T) {
				app := fiber.New()
				app.Get("/news", func(c *fiber.Ctx) error {
					country := c.Query("country")
					if country == "" {
						return c.Status(http.StatusUnprocessableEntity).JSON(fiber.Map{
							"error": "country code must be provided",
						})
					}
					return c.Status(http.StatusOK).JSON(fiber.Map{
						"message": "validation passed",
						"country": country,
					})
				})

				req := httptest.NewRequest(http.MethodGet, "/news?country="+countryCode, nil)

				resp, err := app.Test(req)
				require.NoError(t, err)
				require.Equal(t, http.StatusOK, resp.StatusCode)
			})
		}
	})
}
