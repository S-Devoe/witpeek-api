package router

import (
	"fmt"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/cors"
	"github.com/gofiber/swagger"
	"github.com/witpeek/helpers/responses"
	"github.com/witpeek/internal/auth"
	"github.com/witpeek/internal/deps"
	"github.com/witpeek/internal/follow"
	"github.com/witpeek/internal/middleware"
	"github.com/witpeek/internal/news"
	"github.com/witpeek/internal/upload"
	"github.com/witpeek/internal/users"
)

func SetUpRoutes(appDeps *deps.Dependencies) {
	// Inject logger into responses package
	responses.InjectLogger(appDeps.Logger)

	appDeps.App.Use(cors.New(cors.Config{
		AllowOrigins: "https://*.witpeek.com, http://localhost:3000, http://localhost:5173",
		AllowMethods: "GET, POST, PUT, PATCH, DELETE, OPTIONS",
		AllowHeaders: "Origin, Content-Type, Accept, Authorization",
	}))

	appDeps.App.Get("/api/docs/*", swagger.HandlerDefault)

	api := appDeps.App.Group("/api/v1")

	api.Get("/", func(c *fiber.Ctx) error {
		return c.SendString("Welcome to Witpeek API!")
	})

	// Public routes
	auth.NewHandler(appDeps).RegisterRoutes(api)

	// Auth. Guarded routes
	guardedRoutes := api.Group("", middleware.AuthMiddleware(appDeps.TokenMaker))
	upload.NewHandler(appDeps).RegisterRoutes(guardedRoutes)
	users.NewHandler(appDeps).RegisterRoutes(guardedRoutes)
	follow.NewHandler(appDeps).RegisterRoutes(guardedRoutes)
	news.NewHandler(appDeps).RegisterRoutes(guardedRoutes)

	// Catch-all 404 (must come last)
	appDeps.App.Use("*", func(c *fiber.Ctx) error {
		appDeps.Logger.PrintWarn("⚠️  Route not found", map[string]string{
			"method": c.Method(),
			"url":    c.OriginalURL(),
		})
		return responses.NotFound(c, fmt.Sprintf("⚠️  Route not found: Cannot %s %s", c.Method(), c.OriginalURL()))
	})
}
