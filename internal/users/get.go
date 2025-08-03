package users

import (
	"github.com/gofiber/fiber/v2"
	"github.com/witpeek/internal/helpers/responses"
)

func (h *Handler) GetUserHandler(c *fiber.Ctx) error {
	return responses.OKResponse(c, map[string]interface{}{
		"message": "User retrieved successfully",
	})
}
