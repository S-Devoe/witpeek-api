package responses

import (
	"github.com/gofiber/fiber/v2"
)

type ErrorResponse struct {
	Message    interface{} `json:"message"`    // string or []string
	StatusCode int         `json:"statusCode"` // HTTP status
	Success    bool        `json:"success"`    // Always false
	Data       interface{} `json:"data"`       // Always null
}

func SendErrorResponse(c *fiber.Ctx, statusCode int, message interface{}) error {
	resp := ErrorResponse{
		Data:       nil,
		Message:    message,
		StatusCode: statusCode,
		Success:    false,
	}

	return c.Status(statusCode).JSON(resp)
}

type SuccessResponse[T any] struct {
	Message    string `json:"message"`
	StatusCode int    `json:"statusCode"`
	Success    bool   `json:"success"`
	Data       T      `json:"data"`
}

func NewSuccessResponse[T any](data T, message string, statusCode int) SuccessResponse[T] {
	return SuccessResponse[T]{
		Message:    message,
		StatusCode: statusCode,
		Success:    true,
		Data:       data,
	}
}

func SendSuccessResponse[T any](c *fiber.Ctx, data T, message string, statusCode int) error {
	response := NewSuccessResponse(data, message, statusCode)
	return c.Status(statusCode).JSON(response)
}
