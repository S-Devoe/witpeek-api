package notifications

import (
	"github.com/gofiber/fiber/v2"
	"github.com/witpeek/internal/deps"
	"github.com/witpeek/internal/middleware"
)

// SetupNotificationRoutes sets up notification routes
func SetupNotificationRoutes(router fiber.Router, deps *deps.Dependencies, notificationService *NotificationService) {
	notificationHandler := NewNotificationHandler(deps, notificationService)

	// Notification routes - require authentication
	notifications := router.Group("/notifications")
	notifications.Use(middleware.AuthMiddleware(deps.TokenMaker))

	// Device management
	notifications.Post("/register-device", notificationHandler.RegisterDeviceHandler)
	notifications.Delete("/deactivate-device/:device_token", notificationHandler.DeactivateDeviceHandler)

	// Notification management
	notifications.Get("/", notificationHandler.GetNotificationsHandler)
	notifications.Patch("/:notification_id/read", notificationHandler.MarkNotificationReadHandler)
}
