package router

import (
	"fmt"

	"github.com/gofiber/contrib/websocket"
	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/cors"
	"github.com/gofiber/swagger"
	"github.com/oklog/ulid"
	"github.com/witpeek/helpers/responses"
	"github.com/witpeek/internal/auth"
	"github.com/witpeek/internal/deps"
	"github.com/witpeek/internal/follow"
	"github.com/witpeek/internal/middleware"
	"github.com/witpeek/internal/news"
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

	// Auth. Guarded routes
	guardedRoutes := api.Group("", middleware.AuthMiddleware(appDeps.TokenMaker))
	upload.NewHandler(appDeps).RegisterRoutes(guardedRoutes)
	users.NewHandler(appDeps).RegisterRoutes(guardedRoutes)
	follow.NewHandler(appDeps).RegisterRoutes(guardedRoutes)
	news.NewHandler(appDeps).RegisterRoutes(guardedRoutes)

	// WebSocket Chat System Setup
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
func setupWebSocketRoutes(appDeps *deps.Dependencies) {
	// Create and start the WebSocket hub
	hub := ws.NewHub()
	go hub.Run()

	wsServer := ws.NewWSServer(hub, appDeps)

	// Set the WSServer reference in the hub for offline message handling
	hub.SetWSServer(wsServer)

	// Start Redis subscriber for offline message delivery (if Redis is available)
	if appDeps.RedisClient != nil {
		go ws.StartRedisSubscriber(hub, appDeps.RedisClient)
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
	chatAPI := api.Group("/chat", middleware.AuthMiddleware(appDeps.TokenMaker))

	// Test endpoint to send personal message
	chatAPI.Post("/personal/:userId", func(c *fiber.Ctx) error {
		// Get user ID from JWT token (you'll need to implement this)
		// fromUserID := getUserFromContext(c)

		toUserID := c.Params("userId")
		toID, err := ulid.Parse(toUserID)
		if err != nil {
			return c.Status(400).JSON(fiber.Map{"error": "Invalid user ID"})
		}

		type MessageRequest struct {
			Content string `json:"content"`
		}

		var req MessageRequest
		if err := c.BodyParser(&req); err != nil {
			return c.Status(400).JSON(fiber.Map{"error": "Invalid request body"})
		}

		// For testing, use a dummy user ID - replace with actual user from JWT
		fromUserID, _ := ulid.Parse("01ARZ3NDEKTSV4RRFFQ69G5FAV")
		wsServer.SendPersonalMessage(fromUserID, toID, req.Content)

		return c.JSON(fiber.Map{"message": "Personal message sent successfully"})
	})

	// Test endpoint to send group message
	chatAPI.Post("/group/:roomId", func(c *fiber.Ctx) error {
		roomID := c.Params("roomId")

		type MessageRequest struct {
			Content string `json:"content"`
		}

		var req MessageRequest
		if err := c.BodyParser(&req); err != nil {
			return c.Status(400).JSON(fiber.Map{"error": "Invalid request body"})
		}

		// For testing, use a dummy user ID - replace with actual user from JWT
		fromUserID, _ := ulid.Parse("01ARZ3NDEKTSV4RRFFQ69G5FAV")
		wsServer.SendGroupMessage(fromUserID, roomID, req.Content)

		return c.JSON(fiber.Map{"message": "Group message sent successfully"})
	})

	// Online status endpoints
	chatAPI.Get("/online/users", func(c *fiber.Ctx) error {
		onlineUsers := hub.GetOnlineUsers()
		return c.JSON(fiber.Map{
			"online_users": onlineUsers,
			"count":        len(onlineUsers),
		})
	})

	chatAPI.Get("/online/user/:userId", func(c *fiber.Ctx) error {
		userID := c.Params("userId")
		uid, err := ulid.Parse(userID)
		if err != nil {
			return c.Status(400).JSON(fiber.Map{"error": "Invalid user ID"})
		}

		isOnline := hub.IsUserOnline(uid)
		connectionCount := hub.GetUserConnectionCount(uid)

		return c.JSON(fiber.Map{
			"user_id":          userID,
			"is_online":        isOnline,
			"connection_count": connectionCount,
		})
	})

	chatAPI.Get("/stats", func(c *fiber.Ctx) error {
		return c.JSON(fiber.Map{
			"total_connections": hub.GetTotalConnectionCount(),
			"online_users":      hub.GetOnlineUserCount(),
		})
	})

	// Get user profile information for chat UI
	chatAPI.Get("/users/profile/:userId", func(c *fiber.Ctx) error {
		userID := c.Params("userId")
		uid, err := ulid.Parse(userID)
		if err != nil {
			return c.Status(400).JSON(fiber.Map{"error": "Invalid user ID"})
		}

		// Get user from database
		user, err := appDeps.Store.GetUserByID(c.Context(), uid.String())
		if err != nil {
			return c.Status(404).JSON(fiber.Map{"error": "User not found"})
		}

		// Return relevant profile info for chat
		profile := fiber.Map{
			"id":          user.ID,
			"phoneNumber": user.PhoneNumber,
			"country":     user.Country,
			"isOnline":    hub.IsUserOnline(uid),
			"lastSeen":    nil, // Could be enhanced to track last seen
		}

		// Add name if available
		if user.Name.Valid {
			profile["name"] = user.Name.String
		} else {
			profile["name"] = user.PhoneNumber // Fallback to phone number
		}

		// Add image URL if available
		if user.ImageUrl.Valid {
			profile["imageUrl"] = user.ImageUrl.String
		}

		return c.JSON(profile)
	})

	// Get multiple user profiles for chat UI
	chatAPI.Post("/users/profiles", func(c *fiber.Ctx) error {
		type UserProfilesRequest struct {
			UserIDs []string `json:"userIds"`
		}

		var req UserProfilesRequest
		if err := c.BodyParser(&req); err != nil {
			return c.Status(400).JSON(fiber.Map{"error": "Invalid request body"})
		}

		if len(req.UserIDs) == 0 {
			return c.JSON(fiber.Map{"profiles": []fiber.Map{}})
		}

		var profiles []fiber.Map
		for _, userID := range req.UserIDs {
			uid, err := ulid.Parse(userID)
			if err != nil {
				continue // Skip invalid IDs
			}

			user, err := appDeps.Store.GetUserByID(c.Context(), uid.String())
			if err != nil {
				continue // Skip users not found
			}

			profile := fiber.Map{
				"id":          user.ID,
				"phoneNumber": user.PhoneNumber,
				"country":     user.Country,
				"isOnline":    hub.IsUserOnline(uid),
				"lastSeen":    nil,
			}

			if user.Name.Valid {
				profile["name"] = user.Name.String
			} else {
				profile["name"] = user.PhoneNumber
			}

			if user.ImageUrl.Valid {
				profile["imageUrl"] = user.ImageUrl.String
			}

			profiles = append(profiles, profile)
		}

		return c.JSON(fiber.Map{"profiles": profiles})
	})
}
