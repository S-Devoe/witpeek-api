package responses

import "github.com/gofiber/fiber/v2"

func OKResponse[T any](c *fiber.Ctx, data T, message ...string) error {
	finalMessage := "success"
	if len(message) > 0 && message[0] != "" {
		finalMessage = message[0]
	}
	return SendSuccessResponse(c, data, finalMessage, fiber.StatusOK)
}

func CreatedResponse[T any](c *fiber.Ctx, data T, message ...string) error {
	finalMessage := "resource created successfully"
	if len(message) > 0 && message[0] != "" {
		finalMessage = message[0]
	}
	return SendSuccessResponse(c, data, finalMessage, fiber.StatusCreated)
}

func AcceptedResponse[T any](c *fiber.Ctx, data T, message ...string) error {
	finalMessage := "request accepted"
	if len(message) > 0 && message[0] != "" {
		finalMessage = message[0]
	}
	return SendSuccessResponse(c, data, finalMessage, fiber.StatusAccepted)
}

func DeletedSuccessResponse[T any](c *fiber.Ctx, data T, message ...string) error {
	finalMessage := "resource deleted successfully"
	if len(message) > 0 && message[0] != "" {
		finalMessage = message[0]
	}
	return SendSuccessResponse(c, data, finalMessage, int(fiber.StatusNoContent))
}

func NoContent(c *fiber.Ctx) error {
	return SendSuccessResponse(c, any(nil), "no content", int(fiber.StatusNoContent))
}
