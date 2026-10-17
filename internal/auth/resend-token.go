package auth

import (
	"fmt"

	"github.com/gofiber/fiber/v3"
	"github.com/witpeek/helpers"
	"github.com/witpeek/helpers/responses"
	"github.com/witpeek/helpers/validations"
	"github.com/witpeek/helpers/validator"
	"github.com/witpeek/internal/tokens"
	"github.com/witpeek/internal/users"
)

type ResendActivationResponse struct {
	Message string `json:"message"`
}

// @Accept json
// @Summary Resend Activation Token
// @Description Resends the activation token to the user's email
// @Tags auth
// @Produce json
// @Param body body ResendActivationTokenRequest true "Email for token resend"
// @Router /auth/resend-activation-token [post]
func (h *Handler) ResendActivationTokenHandler(ctx fiber.Ctx) error {
	var req ResendActivationTokenRequest
	if err := validations.ReadJSON(ctx, &req); err != nil {
		return responses.BadRequest(ctx, err)
	}

	v := validator.New()
	validateResendActivationTokenRequest(v, &req)
	if !v.Valid() {
		return responses.ValidationFailed(ctx, v.Errors)
	}

	user, err := users.GetUserByEmailHelper(h.Deps.Store, req.Email)
	if err != nil {
		if err.Error() == users.UserNotFoundConst {
			return responses.NotFound(ctx, fmt.Sprintf("User with email %s not found", maskEmail(req.Email)))
		}
		return responses.ServerError(ctx, err)
	}

	token, err := tokens.ResendToken(h.Deps.Store, user.ID, helpers.DefaultTokenTTL, helpers.TokenScopeActivation, helpers.DefaultTokenLength)
	if err != nil {
		h.Deps.Logger.PrintError(err, map[string]string{
			"error":   err.Error(),
			"message": "error generating resend activation token",
		})
		return responses.RateLimitExceeded(ctx, err.Error())
	}

	h.Deps.BackgroundRoutine(func() {
		err := users.SendActivationOtpEmail(h.Deps, &req.Email, token.Plaintext)
		if err != nil {
			h.Deps.Logger.PrintError(err, map[string]string{
				"error":   err.Error(),
				"user_id": user.ID,
				"message": "error sending activation email",
			})
			return
		}

		h.Deps.Logger.PrintInfo("Activation email sent", map[string]string{
			"user_id": user.ID,
		})
	})

	return responses.OKResponse(ctx, &ResendActivationResponse{
		Message: fmt.Sprintf("Activation token resent to %s", maskEmail(req.Email)),
	})
}
