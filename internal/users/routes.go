package users

import "github.com/gofiber/fiber/v2"

func (h *Handler) RegisterRoutes(router fiber.Router) {
	// userRouter := router.Group("/users")

	h.Deps.App.Post("/api/v1/users/register", h.RegisterUserHandler)

}
