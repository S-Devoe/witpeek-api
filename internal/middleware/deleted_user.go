package middleware

import (
	"github.com/gofiber/fiber/v3"
	"github.com/witpeek/helpers/responses"
	redisx "github.com/witpeek/infra/redis"
	tokenizer "github.com/witpeek/internal/auth_token"
)

// RejectDeletedUsers must run after AuthMiddleware. Access tokens are
// stateless JWTs, so one issued before the account was deleted would otherwise
// keep working until it expires; this rejects it as an invalid token.
func RejectDeletedUsers(redisClient *redisx.RedisClient) fiber.Handler {
	return func(c fiber.Ctx) error {
		if redisClient == nil {
			return c.Next()
		}
		payload, ok := c.Locals(AuthorizationPayloadKey).(*tokenizer.Payload)
		if !ok || payload == nil {
			return c.Next()
		}
		if redisx.IsUserDeleted(c.Context(), redisClient.Client, payload.Sub) {
			return responses.InvalidToken(c)
		}
		return c.Next()
	}
}
