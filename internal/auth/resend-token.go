package auth

import (
	"fmt"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/witpeek/helpers"
	"github.com/witpeek/helpers/responses"
	"github.com/witpeek/helpers/validations"
	"github.com/witpeek/helpers/validator"
	"github.com/witpeek/infra/mailer"
	"github.com/witpeek/internal/tokens"
	"github.com/witpeek/internal/users"
)

type ResendActivationResponse struct {
	Message string `json:"message"`
}

// @Accept json
// @Summary Resend Activation Token
// @Description Resends the activation token to the user's phone number
// @Tags auth
// @Produce json
// @Param body body ResendActivationTokenRequest true "Phone number and country dial code for token resend"
// @Router /auth/resend-activation-token [post]
func (h *Handler) ResendActivationTokenHandler(ctx *fiber.Ctx) error {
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
			return responses.NotFound(ctx, fmt.Sprintf("User with email %s not found", req.Email))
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
		data := map[string]string{
			"Email": req.Email,
			"OTP":   token.Plaintext,
			"Year":  fmt.Sprintf("%d", time.Now().Year()),
		}

		plainText := fmt.Sprintf("Hi %s,\n\nYour OTP for activating your NexPeek account is: %s\n\nThis OTP is valid for %d minutes.\n\nThank you,\nNexPeek Team", req.Email, token.Plaintext, int(helpers.DefaultTokenTTL.Minutes()))
		err = h.Deps.Mailer.SendMailTemplate(req.Email, "Activate Your NexPeek Account", mailer.TemplateActivateAccountMail, data, plainText)

		h.Deps.Logger.PrintInfo("Activation email sent", map[string]string{
			"email": req.Email,
		})

		if err != nil {
			h.Deps.Logger.PrintError(err, map[string]string{
				"error":   err.Error(),
				"message": "error sending activation email",
			})

		}
	})

	return responses.OKResponse(ctx, &ResendActivationResponse{
		Message: fmt.Sprintf("Activation token resent to %s", req.Email),
	})
}
