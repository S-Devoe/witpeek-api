package users

import "github.com/gofiber/fiber/v2"

func (h *Handler) RegisterRoutes(router fiber.Router) {
	userRouter := router.Group("/users")
	userRouter.Get("/profile", h.GetLoggedInUserHandler)
	userRouter.Patch("/profile", h.UpdateUserHandler)

}
