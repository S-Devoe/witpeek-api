package router

import (
	"fmt"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/cors"
	"github.com/gofiber/swagger"
	"github.com/witpeek/internal/auth"
	"github.com/witpeek/internal/deps"
	"github.com/witpeek/internal/helpers/responses"
	"github.com/witpeek/internal/users"
)

func SetUpRoutes(appDeps *deps.Dependencies) {
	appDeps.App.Use(cors.New(cors.Config{
		AllowOrigins: "https://*.witpeek.com, http://localhost:3000",
		AllowMethods: "GET, POST, PUT, PATCH, DELETE, OPTIONS",
		AllowHeaders: "Origin, Content-Type, Accept, Authorization",
	}))

	appDeps.App.Get("/api/docs/*", swagger.HandlerDefault)

	api := appDeps.App.Group("/api/v1")

	api.Get("/", func(c *fiber.Ctx) error {
		return c.SendString("Welcome to Witpeek API!")
	})

	users.NewHandler(appDeps).RegisterRoutes(api)
	auth.NewHandler(appDeps).RegisterRoutes(api)

	// Catch-all 404 (must come last)
	appDeps.App.Use("*", func(c *fiber.Ctx) error {
		appDeps.Logger.PrintWarn("⚠️  Route not found", map[string]string{
			"method": c.Method(),
			"url":    c.OriginalURL(),
		})
		return responses.NotFound(c, fmt.Sprintf("⚠️  Route not found: Cannot %s %s", c.Method(), c.OriginalURL()))
	})
}
