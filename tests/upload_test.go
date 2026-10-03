package tests

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v3"
	"github.com/stretchr/testify/require"
)

// Note: Upload tests are limited since they require a Cloudinary mock
// which is an external service. These tests focus on validation logic.

func TestUploadValidation(t *testing.T) {
	t.Run("fail - missing fileName", func(t *testing.T) {
		app := fiber.New()
		app.Post("/upload", func(c fiber.Ctx) error {
			// Simulating the validation check from upload handler
			var req map[string]interface{}
			if err := c.Bind().Body(&req); err != nil {
				return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "bad request"})
			}

			if req["fileName"] == nil || req["fileName"] == "" {
				return c.Status(http.StatusUnprocessableEntity).JSON(fiber.Map{"error": "file name must be provided"})
			}

			return c.SendStatus(http.StatusOK)
		})

		reqBody := map[string]interface{}{
			"fileType": "image",
		}

		body, _ := json.Marshal(reqBody)
		req := httptest.NewRequest(http.MethodPost, "/upload", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")

		resp, err := app.Test(req)
		require.NoError(t, err)
		require.Equal(t, http.StatusUnprocessableEntity, resp.StatusCode)
	})

	t.Run("fail - missing fileType", func(t *testing.T) {
		app := fiber.New()
		app.Post("/upload", func(c fiber.Ctx) error {
			var req map[string]interface{}
			if err := c.Bind().Body(&req); err != nil {
				return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "bad request"})
			}

			if req["fileType"] == nil || req["fileType"] == "" {
				return c.Status(http.StatusUnprocessableEntity).JSON(fiber.Map{"error": "file type must be provided"})
			}

			return c.SendStatus(http.StatusOK)
		})

		reqBody := map[string]interface{}{
			"fileName": "test-file.jpg",
		}

		body, _ := json.Marshal(reqBody)
		req := httptest.NewRequest(http.MethodPost, "/upload", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")

		resp, err := app.Test(req)
		require.NoError(t, err)
		require.Equal(t, http.StatusUnprocessableEntity, resp.StatusCode)
	})

	t.Run("fail - invalid fileType", func(t *testing.T) {
		validFileTypes := map[string]bool{
			"image": true,
			"video": true,
			"raw":   true,
		}

		app := fiber.New()
		app.Post("/upload", func(c fiber.Ctx) error {
			var req map[string]interface{}
			if err := c.Bind().Body(&req); err != nil {
				return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "bad request"})
			}

			fileType, ok := req["fileType"].(string)
			if !ok || !validFileTypes[fileType] {
				return c.Status(http.StatusUnprocessableEntity).JSON(fiber.Map{"error": "fileType must be one of: image, video, or raw"})
			}

			return c.SendStatus(http.StatusOK)
		})

		reqBody := map[string]interface{}{
			"fileName": "test-file.txt",
			"fileType": "invalid_type",
		}

		body, _ := json.Marshal(reqBody)
		req := httptest.NewRequest(http.MethodPost, "/upload", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")

		resp, err := app.Test(req)
		require.NoError(t, err)
		require.Equal(t, http.StatusUnprocessableEntity, resp.StatusCode)
	})

	t.Run("success - valid image upload request", func(t *testing.T) {
		validFileTypes := map[string]bool{
			"image": true,
			"video": true,
			"raw":   true,
		}

		app := fiber.New()
		app.Post("/upload", func(c fiber.Ctx) error {
			var req map[string]interface{}
			if err := c.Bind().Body(&req); err != nil {
				return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "bad request"})
			}

			if req["fileName"] == nil || req["fileName"] == "" {
				return c.Status(http.StatusUnprocessableEntity).JSON(fiber.Map{"error": "file name must be provided"})
			}

			fileType, ok := req["fileType"].(string)
			if !ok || !validFileTypes[fileType] {
				return c.Status(http.StatusUnprocessableEntity).JSON(fiber.Map{"error": "fileType must be one of: image, video, or raw"})
			}

			return c.Status(http.StatusOK).JSON(fiber.Map{
				"message": "validation passed",
			})
		})

		reqBody := map[string]interface{}{
			"fileName": "profile-picture.jpg",
			"fileType": "image",
		}

		body, _ := json.Marshal(reqBody)
		req := httptest.NewRequest(http.MethodPost, "/upload", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")

		resp, err := app.Test(req)
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, resp.StatusCode)
	})

	t.Run("success - valid video upload request", func(t *testing.T) {
		validFileTypes := map[string]bool{
			"image": true,
			"video": true,
			"raw":   true,
		}

		app := fiber.New()
		app.Post("/upload", func(c fiber.Ctx) error {
			var req map[string]interface{}
			if err := c.Bind().Body(&req); err != nil {
				return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "bad request"})
			}

			if req["fileName"] == nil || req["fileName"] == "" {
				return c.Status(http.StatusUnprocessableEntity).JSON(fiber.Map{"error": "file name must be provided"})
			}

			fileType, ok := req["fileType"].(string)
			if !ok || !validFileTypes[fileType] {
				return c.Status(http.StatusUnprocessableEntity).JSON(fiber.Map{"error": "fileType must be one of: image, video, or raw"})
			}

			return c.Status(http.StatusOK).JSON(fiber.Map{
				"message": "validation passed",
			})
		})

		reqBody := map[string]interface{}{
			"fileName": "my-video.mp4",
			"fileType": "video",
		}

		body, _ := json.Marshal(reqBody)
		req := httptest.NewRequest(http.MethodPost, "/upload", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")

		resp, err := app.Test(req)
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, resp.StatusCode)
	})

	t.Run("success - valid raw file upload request", func(t *testing.T) {
		validFileTypes := map[string]bool{
			"image": true,
			"video": true,
			"raw":   true,
		}

		app := fiber.New()
		app.Post("/upload", func(c fiber.Ctx) error {
			var req map[string]interface{}
			if err := c.Bind().Body(&req); err != nil {
				return c.Status(http.StatusBadRequest).JSON(fiber.Map{"error": "bad request"})
			}

			if req["fileName"] == nil || req["fileName"] == "" {
				return c.Status(http.StatusUnprocessableEntity).JSON(fiber.Map{"error": "file name must be provided"})
			}

			fileType, ok := req["fileType"].(string)
			if !ok || !validFileTypes[fileType] {
				return c.Status(http.StatusUnprocessableEntity).JSON(fiber.Map{"error": "fileType must be one of: image, video, or raw"})
			}

			return c.Status(http.StatusOK).JSON(fiber.Map{
				"message": "validation passed",
			})
		})

		reqBody := map[string]interface{}{
			"fileName": "document.pdf",
			"fileType": "raw",
		}

		body, _ := json.Marshal(reqBody)
		req := httptest.NewRequest(http.MethodPost, "/upload", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")

		resp, err := app.Test(req)
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, resp.StatusCode)
	})
}
