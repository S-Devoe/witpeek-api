package middleware

import (
	"strings"

	"github.com/gofiber/fiber/v2"
	tokenizer "github.com/witpeek/internal/auth_token"
	"github.com/witpeek/internal/helpers/responses"
	"github.com/witpeek/internal/helpers/validator"
)

const (
	AuthorizationHeaderKey  = "authorization"
	AuthorizationTypeBearer = "bearer"
	AuthorizationPayloadKey = "authorization_payload"
)

func AuthMiddleware(tokenMaker tokenizer.Maker) fiber.Handler {
	return func(c *fiber.Ctx) error {
		authHeader := c.Get("Authorization")
		if authHeader == "" {
			return responses.SendErrorResponse(c, fiber.StatusUnauthorized, "missing authorization header")
		}

		parts := strings.Split(authHeader, " ")
		if len(parts) != 2 || parts[0] != "Bearer" {
			return responses.SendErrorResponse(c, fiber.StatusUnauthorized, "invalid authorization header format")
		}

		token := parts[1]
		v := validator.New()

		if v.Check(token != "", "invalid token provided"); !v.Valid() {
			return responses.InvalidToken(c)
		}

		payload, err := tokenMaker.VerifyToken(token)
		if err != nil {
			return responses.InvalidToken(c)

		}

		// Store payload object in context locals
		c.Locals(AuthorizationPayloadKey, payload)

		return c.Next()
	}
}
