package router

import (
	"fmt"
	"time"

	swagger "github.com/gofiber/contrib/v3/swaggo"
	"github.com/gofiber/contrib/v3/websocket"
	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/cors"
	"github.com/witpeek/helpers/responses"
	alertsettings "github.com/witpeek/internal/alert_settings"
	"github.com/witpeek/internal/auth"
	"github.com/witpeek/internal/chats"
	"github.com/witpeek/internal/comments"
	"github.com/witpeek/internal/deps"
	"github.com/witpeek/internal/follow"
	"github.com/witpeek/internal/incidents"
	"github.com/witpeek/internal/livestream"
	"github.com/witpeek/internal/middleware"
	"github.com/witpeek/internal/news"
	"github.com/witpeek/internal/notifications"
	"github.com/witpeek/internal/posts"
	trustedcontacts "github.com/witpeek/internal/trusted_contacts"
	"github.com/witpeek/internal/upload"
	"github.com/witpeek/internal/users"
	ws "github.com/witpeek/internal/websocket"
)

func SetUpRoutes(appDeps *deps.Dependencies) {
	responses.InjectLogger(appDeps.Logger)

	appDeps.App.Use(cors.New(cors.Config{
		AllowOrigins: []string{"*"},
		AllowMethods: []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowHeaders: []string{
			"Origin", "Content-Type", "Accept", "Authorization", "Upgrade", "Connection",
			"Sec-WebSocket-Key", "Sec-WebSocket-Version", "Sec-WebSocket-Protocol",
		},
		AllowCredentials: false,
	}))

	appDeps.App.Get("/api/docs/*", swagger.HandlerDefault)

	api := appDeps.App.Group("/api/v1")

	api.Get("/", func(c fiber.Ctx) error {
		return c.SendString("Welcome to Witpeek API!")
	})

	// Public routes
	auth.NewHandler(appDeps).RegisterRoutes(api)
	notifications.NewNotificationHandler(appDeps).RegisterRoutes(api)
	livestream.NewHandler(appDeps).RegisterUnguaredRoutes(api)

	// Auth. Guarded routes
	guardedRoutes := api.Group("", middleware.AuthMiddleware(appDeps.TokenMaker))
	upload.NewHandler(appDeps).RegisterRoutes(guardedRoutes)
	users.NewHandler(appDeps).RegisterRoutes(guardedRoutes)
	follow.NewHandler(appDeps).RegisterRoutes(guardedRoutes)
	livestream.NewHandler(appDeps).RegisterRoutes(guardedRoutes)
	news.NewHandler(appDeps).RegisterRoutes(guardedRoutes)
	posts.NewHandler(appDeps).RegisterRoutes(guardedRoutes)
	comments.NewHandler(appDeps).RegisterRoutes(guardedRoutes)
	auth.NewHandler(appDeps).GuardedAuthRoutes(guardedRoutes)
	incidents.NewHandler(appDeps).RegisterRoutes(guardedRoutes)
	alertsettings.NewHandler(appDeps).RegisterRoutes(guardedRoutes)
	trustedcontacts.NewHandler(appDeps).RegisterRoutes(guardedRoutes)

	setupWebSocketRoutes(appDeps)

	// Catch-all 404 (must come last)
	appDeps.App.Use("*", func(c fiber.Ctx) error {
		appDeps.Logger.PrintWarn("⚠️  Route not found", map[string]string{
			"method": c.Method(),
			"url":    c.OriginalURL(),
		})
		return responses.NotFound(c, fmt.Sprintf("⚠️  Route not found: Cannot %s %s", c.Method(), c.OriginalURL()))
	})
}

// setupWebSocketRoutes configures the WebSocket chat system routes
func setupWebSocketRoutes(appDeps *deps.Dependencies) {
	// 64 shards / 16 workers keeps lock contention low for large connection counts.
	hub := ws.NewScalableHub(64, 16, appDeps.RedisClient.Client, fmt.Sprintf("node-%d", time.Now().Unix()))
	hub.Start()
	appDeps.Wg.Add(1)
	go func() {
		defer appDeps.Wg.Done()
		<-appDeps.Ctx.Done()
		hub.Stop()
	}()

	wsServer := ws.NewWSServer(hub, appDeps)

	// Start RabbitMQ subscriber for WebSocket broadcasts (if RabbitMQ is available)
	if appDeps.RabbitMQClient != nil {
		appDeps.Wg.Add(1)
		go func() {
			defer appDeps.Wg.Done()
			ws.StartRabbitMQSubscriber(appDeps.Ctx, hub, appDeps.RabbitMQClient, wsServer.ServerID)
		}()
	}

	// Add WebSocket upgrade middleware check
	appDeps.App.Use("/ws", func(c fiber.Ctx) error {
		// IsWebSocketUpgrade returns true if the client
		// requested upgrade to the WebSocket protocol.
		if websocket.IsWebSocketUpgrade(c) {
			c.Locals("allowed", true)
			return c.Next()
		}
		return fiber.ErrUpgradeRequired
	})

	appDeps.App.Get("/ws", wsServer.HandleWebSocket())

	// Add test REST endpoints for Postman testing
	api := appDeps.App.Group("/api/v1")
	chatAPI := api.Group("", middleware.AuthMiddleware(appDeps.TokenMaker))
	chats.NewHandler(appDeps, wsServer).RegisterRoutes(chatAPI)
}
