package upload

import "github.com/gofiber/fiber/v2"

func (h *Handler) RegisterRoutes(router fiber.Router) {
	uploadRouter := router.Group("/upload")
	uploadRouter.Post("/", h.UploadFile)

}
