package responses

import (
	"github.com/gofiber/fiber/v3"
)

type ErrorResponse struct {
	Message    interface{} `json:"message"`                  // string or []string
	StatusCode int         `json:"statusCode" example:"400"` // HTTP status
	Success    bool        `json:"success" example:"false"`  // Always false
	Data       interface{} `json:"data"`                     // Always null
}

func SendErrorResponse(c fiber.Ctx, statusCode int, message interface{}) error {
	resp := ErrorResponse{
		Data:       nil,
		Message:    message,
		StatusCode: statusCode,
		Success:    false,
	}

	return c.Status(statusCode).JSON(resp)
}

type SuccessResponse[T any] struct {
	Message    string `json:"message" example:"success"`
	StatusCode int    `json:"statusCode" example:"200"`
	Success    bool   `json:"success" example:"true"`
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

func SendSuccessResponse[T any](c fiber.Ctx, data T, message string, statusCode int) error {
	response := NewSuccessResponse(data, message, statusCode)
	return c.Status(statusCode).JSON(response)
}

type PaginatedData[T any] struct {
	Results    []T   `json:"results"`
	Page       int32 `json:"page"`
	Limit      int32 `json:"limit"`
	TotalPages int32 `json:"totalPages"`
}

type PaginatedResponse[T any] struct {
	StatusCode int              `json:"statusCode"`
	Message    string           `json:"message"`
	Success    bool             `json:"success"`
	Data       PaginatedData[T] `json:"data"`
}

func CreatePaginatedResponse[T any](statusCode int, results []T, page, limit int32, maxPages int32, message string) PaginatedResponse[T] {

	return PaginatedResponse[T]{
		StatusCode: statusCode,
		Message:    message,
		Success:    statusCode == fiber.StatusOK,
		Data: PaginatedData[T]{
			Results:    results,
			Page:       page,
			Limit:      limit,
			TotalPages: maxPages,
		},
	}
}

func SendPaginatedResponse[T any](c fiber.Ctx, statusCode int, results []T, page, limit int32, totalPages int32, message ...string) error {
	finalMessage := "data fetched successfully"
	if len(message) > 0 && message[0] != "" {
		finalMessage = message[0]
	}
	response := CreatePaginatedResponse(statusCode, results, page, limit, totalPages, finalMessage)
	return c.Status(statusCode).JSON(response)
}

// Envelope documents the success response wrapper in Swagger. Handlers send
// SuccessResponse[T]; swag can't resolve generic types, so annotations use
// `responses.Envelope{data=pkg.Type}` instead. Not used at runtime.
type Envelope struct {
	Message    string      `json:"message" example:"success"`
	StatusCode int         `json:"statusCode" example:"200"`
	Success    bool        `json:"success" example:"true"`
	Data       interface{} `json:"data"`
}
