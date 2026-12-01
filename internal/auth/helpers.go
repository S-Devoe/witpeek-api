package auth

import (
	"errors"
	"strings"

	"github.com/gofiber/fiber/v3"
	"github.com/witpeek/helpers/responses"
	"github.com/witpeek/internal/tokens"
)

// maskEmail hides most of the local part of an email address so responses
// can confirm which account they refer to without echoing the full address.
func maskEmail(email string) string {
	local, domain, ok := strings.Cut(email, "@")
	if !ok || local == "" {
		return "your email"
	}
	return local[:1] + strings.Repeat("*", max(len(local)-1, 3)) + "@" + domain
}

// otpIssueError maps an error from tokens.ResendToken to a response: the
// resend cooldown becomes a 429 with its user-facing message; anything else
// is an internal error whose details must not reach the client.
func otpIssueError(ctx fiber.Ctx, err error) error {
	var cooldown *tokens.CooldownError
	if errors.As(err, &cooldown) {
		return responses.RateLimitExceeded(ctx, cooldown.Error())
	}
	return responses.ServerError(ctx, err)
}
