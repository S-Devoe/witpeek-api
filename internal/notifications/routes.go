package notifications

import (
	"github.com/gofiber/fiber/v3"
)

// SetupNotificationRoutes sets up notification routes
func (h *NotificationHandler) RegisterRoutes(router fiber.Router) {

	notifications := router.Group("/notifications")

	notifications.Post("/register-device", h.RegisterDeviceHandler)
	notifications.Delete("/deactivate-device/:deviceToken", h.DeactivateDeviceHandler)

}
