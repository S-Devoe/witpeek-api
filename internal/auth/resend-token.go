package auth

import (
	"fmt"

	"github.com/gofiber/fiber/v2"
	"github.com/witpeek/helpers"
	"github.com/witpeek/helpers/responses"
	"github.com/witpeek/helpers/validations"
	"github.com/witpeek/helpers/validator"
	twiliosender "github.com/witpeek/infra/twilio"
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

	fullPhoneNumber := fmt.Sprintf("%s%s", req.CountryDialCode, req.PhoneNumber)

	user, err := users.GetUserByFullPhoneNumberHelper(h.Deps.Store, fullPhoneNumber)
	if err != nil {
		if err.Error() == users.UserNotFoundConst {
			return responses.NotFound(ctx, "User not found")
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

	twilioErr := h.Deps.Twilio.SendOTP(fullPhoneNumber, token.Plaintext, twiliosender.CodeTypeVerification)
	if twilioErr != nil {
		h.Deps.Logger.PrintError(twilioErr, map[string]string{
			"error":   twilioErr.Error(),
			"message": "error sending OTP via Twilio",
		})
		return responses.ServerError(ctx, twilioErr)
	}

	return responses.OKResponse(ctx, &ResendActivationResponse{
		Message: fmt.Sprintf("Activation token resent to %s", fullPhoneNumber),
	})
}
