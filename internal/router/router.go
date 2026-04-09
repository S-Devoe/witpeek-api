package router

import (
	"fmt"
	"log"
	"time"

	"github.com/gofiber/contrib/websocket"
	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/cors"
	"github.com/gofiber/swagger"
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
	// Inject logger into responses package
	responses.InjectLogger(appDeps.Logger)

	appDeps.App.Use(cors.New(cors.Config{
		AllowOrigins:     "*",
		AllowMethods:     "GET,POST,PUT,PATCH,DELETE,OPTIONS",
		AllowHeaders:     "Origin,Content-Type,Accept,Authorization,Upgrade,Connection,Sec-WebSocket-Key,Sec-WebSocket-Version,Sec-WebSocket-Protocol",
		AllowCredentials: false,
	}))

	appDeps.App.Get("/api/docs/*", swagger.HandlerDefault)

	api := appDeps.App.Group("/api/v1")

	api.Get("/", func(c *fiber.Ctx) error {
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
	appDeps.App.Use("*", func(c *fiber.Ctx) error {
		appDeps.Logger.PrintWarn("⚠️  Route not found", map[string]string{
			"method": c.Method(),
			"url":    c.OriginalURL(),
		})
		return responses.NotFound(c, fmt.Sprintf("⚠️  Route not found: Cannot %s %s", c.Method(), c.OriginalURL()))
	})
}

// setupWebSocketRoutes configures WebSocket chat system routes
// setupWebSocketRoutes configures WebSocket chat system routes with scalable architecture
func setupWebSocketRoutes(appDeps *deps.Dependencies) {
	// Create and start the ScalableHub with optimal settings for 100K users
	shardCount := 64  // Increase shards for 100K users (64 shards = ~1,562 users per shard)
	workerCount := 16 // Increase workers based on server CPU cores
	nodeID := fmt.Sprintf("node-%d", time.Now().Unix())

	// Use ScalableHub for high concurrency
	var hub ws.HubInterface
	if appDeps.RedisClient != nil {
		// Use ScalableHub with Redis for distributed setup
		scalableHub := ws.NewScalableHub(shardCount, workerCount, appDeps.RedisClient.Client, nodeID)
		appDeps.Wg.Add(1)
		go func() {
			defer appDeps.Wg.Done()
			scalableHub.Start() // Start background workers
			// Wait for context cancellation, then stop
			<-appDeps.Ctx.Done()
			log.Printf("Router: Context cancelled, stopping ScalableHub...")
			scalableHub.Stop() // Properly stop the hub
		}()
		hub = scalableHub

		// Start distributed WebSocket manager for cross-server communication using RabbitMQ
		distManager := ws.NewDistributedWSManager(nodeID, appDeps.RedisClient.Client, appDeps.RabbitMQClient, scalableHub)
		appDeps.Wg.Add(1)
		go func() {
			defer appDeps.Wg.Done()
			distManager.Start()
			// Wait for context cancellation, then stop
			<-appDeps.Ctx.Done()
			log.Printf("Router: Context cancelled, stopping DistributedWSManager...")
			distManager.Stop()
		}()
	} else {
		// Fallback to regular Hub if no Redis
		regularHub := ws.NewHub()
		appDeps.Wg.Add(1)
		go func() {
			defer appDeps.Wg.Done()
			regularHub.Run()
		}()
		hub = regularHub
	}

	wsServer := ws.NewWSServer(hub, appDeps)

	// Set the WSServer reference in the hub for offline message handling
	hub.SetWSServer(wsServer)

	// Start RabbitMQ subscriber for WebSocket broadcasts (if RabbitMQ is available)
	if appDeps.RabbitMQClient != nil {
		appDeps.Wg.Add(1)
		go func() {
			defer appDeps.Wg.Done()
			ws.StartRabbitMQSubscriber(appDeps.Ctx, hub, appDeps.RabbitMQClient, wsServer.ServerID)
		}()
	}

	// Add WebSocket upgrade middleware check
	appDeps.App.Use("/ws", func(c *fiber.Ctx) error {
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

	// Online status endpoints
	// chatAPI.Get("/online/users", func(c *fiber.Ctx) error {
	// 	onlineUsers := hub.GetOnlineUsers()
	// 	return c.JSON(fiber.Map{
	// 		"online_users": onlineUsers,
	// 		"count":        len(onlineUsers),
	// 	})
	// })

	// chatAPI.Get("/stats", func(c *fiber.Ctx) error {
	// 	return c.JSON(fiber.Map{
	// 		"total_connections": hub.GetTotalConnectionCount(),
	// 		"online_users":      hub.GetOnlineUserCount(),
	// 	})
	// })

}
