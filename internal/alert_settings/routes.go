package alertsettings

import "github.com/gofiber/fiber/v2"

func (h *Handler) RegisterRoutes(router fiber.Router) {
	alertRouter := router.Group("/alert-settings")
	alertRouter.Post("", h.CreateAlertSettingsHandler)
	alertRouter.Patch("", h.UpdateAlertSettingsHandler)
	alertRouter.Get("", h.GetAlertSettingsHandler)
}
