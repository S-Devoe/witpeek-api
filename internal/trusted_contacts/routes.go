package trustedcontacts

import "github.com/gofiber/fiber/v3"

func (h *Handler) RegisterRoutes(router fiber.Router) {
	tcRouter := router.Group("/trusted-contacts")
	tcRouter.Post("/:id", h.AddTrustedContactHandler)
	tcRouter.Delete("/:id", h.RemoveTrustedContactHandler)
	tcRouter.Get("", h.GetTrustedContactsHandler)
}
