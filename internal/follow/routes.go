package follow

import "github.com/gofiber/fiber/v2"

func (h *Handler) RegisterRoutes(router fiber.Router) {
	followRouter := router.Group("/follow")
	followRouter.Post("/:id", h.FollowUserHandler)
	followRouter.Delete("/remove/:id", h.UnfollowUserHandler)
}
