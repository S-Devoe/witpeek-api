package news

import "github.com/gofiber/fiber/v2"

func (h *Handler) RegisterRoutes(router fiber.Router) {
	newsRouter := router.Group("/news")
	newsRouter.Get("", h.GetNewsHandler)

}
