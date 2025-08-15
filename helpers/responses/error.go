package responses

import (
	"fmt"
	"net/http"

	"github.com/gofiber/fiber/v2"
)

func BadRequest(c *fiber.Ctx, err error) error {
	logger.PrintInfo("Bad Request", map[string]string{
		"error":  err.Error(),
		"method": c.Method(),
		"url":    c.OriginalURL(),
	})
	return SendErrorResponse(c, http.StatusBadRequest, err.Error())
}

func NotFound(c *fiber.Ctx, message ...string) error {
	defaultMessage := "the requested resource could not be found"

	if len(message) > 0 && message[0] != "" {
		return SendErrorResponse(c, http.StatusNotFound, message[0])
	}

	return SendErrorResponse(c, http.StatusNotFound, defaultMessage)

}

func MethodNotAllowed(c *fiber.Ctx) error {
	return SendErrorResponse(c, http.StatusMethodNotAllowed, fmt.Sprintf("the %s method is not supported for this resource", c.Method()))
}

func ServerError(c *fiber.Ctx, err error) error {
	// Optionally log the error here
	logger.PrintError(err, map[string]string{
		"error":  err.Error(),
		"method": c.Method(),
		"url":    c.OriginalURL(),
	})
	return SendErrorResponse(c, http.StatusInternalServerError, "an error occurred and we could not process your request")
}

func AuthRequired(c *fiber.Ctx) error {
	return SendErrorResponse(c, http.StatusUnauthorized, "you must be authenticated to access this resource")
}

func InvalidToken(c *fiber.Ctx) error {
	c.Set("WWW-Authenticate", "Bearer")

	return SendErrorResponse(c, http.StatusUnauthorized, "invalid or expired authentication token")
}

func InvalidCredentials(c *fiber.Ctx) error {
	return SendErrorResponse(c, http.StatusUnauthorized, "invalid authentication credentials")
}

func NotPermitted(c *fiber.Ctx) error {
	return SendErrorResponse(c, http.StatusForbidden, "your user account does not have permission to access this resource")
}

func ForbiddenRequest(c *fiber.Ctx, message ...string) error {
	defaultMessage := "you do not have permission to access this resource"
	if len(message) > 0 && message[0] != "" {
		return SendErrorResponse(c, http.StatusForbidden, message[0])
	}
	return SendErrorResponse(c, http.StatusForbidden, defaultMessage)
}

func InActiveAccount(c *fiber.Ctx) error {
	return SendErrorResponse(c, http.StatusForbidden, "your user account must be activated to access this resource")
}

func Conflict(c *fiber.Ctx, message ...string) error {
	defaultMessage := "the request could not be completed due to a conflict with the current state of the resource"
	if len(message) > 0 && message[0] != "" {
		return SendErrorResponse(c, http.StatusConflict, message[0])
	}

	return SendErrorResponse(c, http.StatusConflict, defaultMessage)
}

func RateLimitExceeded(c *fiber.Ctx, message ...string) error {
	defaultMessage := "you have exceeded the allowed number of requests, please try again later"
	if len(message) > 0 && message[0] != "" {
		return SendErrorResponse(c, http.StatusTooManyRequests, message[0])
	}
	return SendErrorResponse(c, http.StatusTooManyRequests, defaultMessage)
}

func ValidationFailed(c *fiber.Ctx, errors []string) error {
	return SendErrorResponse(c, http.StatusUnprocessableEntity, errors)
}
