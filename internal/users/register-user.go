package users

import (
	"context"
	"fmt"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/witpeek/helpers"
	"github.com/witpeek/helpers/constants"
	"github.com/witpeek/helpers/responses"
	"github.com/witpeek/helpers/validations"
	"github.com/witpeek/helpers/validator"
	"github.com/witpeek/infra/mailer"
	db "github.com/witpeek/internal/db/sqlc"

	"github.com/witpeek/internal/tokens"
)

// @Accept json
// @Summary Create User
// @Description Creates a new user account with the provided details
// @Tags auth
// @Produce json
// @Success 201 {object} UserResponse "User account created successfully"
// @Param body body CreateUserRequest true "User details for account creation"
// @Router /auth/register-user [post]
func (h *Handler) RegisterUserHandler(ctx *fiber.Ctx) error {
	var req CreateUserRequest

	if err := validations.ReadJSON(ctx, &req); err != nil {
		return responses.BadRequest(ctx, err)
	}

	userId, err := helpers.GenerateULID()
	if err != nil {
		return responses.ServerError(ctx, err)
	}

	v := validator.New()
	validateCreateUserRequest(v, &req)
	if !v.Valid() {
		return responses.ValidationFailed(ctx, v.Errors)
	}

	arg := db.CreateUserPartialParams{
		ID:              userId.String(),
		Country:         req.Country,
		PhoneNumber:     req.PhoneNumber,
		CountryDialCode: req.CountryDialCode,
		Email:           helpers.StringToPGText(req.Email),
	}

	goCtx, cancel := context.WithTimeout(context.Background(), constants.DefaultContextTimeout)
	defer cancel()

	user, err := h.Deps.Store.CreateUserPartial(goCtx, arg)
	if err != nil {
		if db.ErrorCode(err) == db.UniqueViolation {
			return responses.Conflict(ctx, "This phone number or email is already already registered")
		}
		return responses.ServerError(ctx, err)
	}

	h.Deps.BackgroundRoutine(func() {
		uEmail := helpers.PGTextToString(user.Email)
		token, err := tokens.ResendToken(h.Deps.Store, user.ID, helpers.DefaultTokenTTL, helpers.TokenScopeActivation, helpers.DefaultTokenLength)
		if err != nil {
			h.Deps.Logger.PrintError(err, map[string]string{
				"error":   err.Error(),
				"message": "error sending activation email",
			})
		}

		data := map[string]string{
			"Email": uEmail,
			"OTP":   token.Plaintext,
			"Year":  fmt.Sprintf("%d", time.Now().Year()),
		}
		plainText := fmt.Sprintf("Hi %s,\n\nYour OTP for activating your NexPeek account is: %s\n\nThis OTP is valid for %d minutes.\n\nThank you,\nNexPeek Team", uEmail, token.Plaintext, int(helpers.DefaultTokenTTL.Minutes()))

		err = h.Deps.Mailer.SendMailTemplate(uEmail, "Activate Your NexPeek Account", mailer.TemplateActivateAccountMail, data, plainText)

		h.Deps.Logger.PrintInfo("Activation email sent", map[string]string{
			"email": uEmail,
		})
		if err != nil {
			h.Deps.Logger.PrintError(err, map[string]string{
				"error":   err.Error(),
				"message": "error sending activation email",
			})
		}
	})

	return responses.CreatedResponse(ctx, &UserResponse{
		ID:                user.ID,
		Name:              helpers.PGTextToStringOrNil(user.Name),
		PhoneNumber:       user.PhoneNumber,
		CountryDialCode:   user.CountryDialCode,
		Country:           user.Country,
		FullPhoneNumber:   user.FullPhoneNumber,
		ImageUrl:          helpers.PGTextToStringOrNil(user.ImageUrl),
		Email:             helpers.PGTextToStringOrNil(user.Email),
		IsAccountVerified: user.IsAccountVerified,
		IsSuspended:       user.IsSuspended,
		CreatedAt:         user.CreatedAt,
		UpdatedAt:         user.UpdatedAt,
		FirstName:         helpers.PGTextToStringOrNil(user.FirstName),
		LastName:          helpers.PGTextToStringOrNil(user.LastName),
		Username:          helpers.PGTextToStringOrNil(user.Username),
		ProfileType:       user.ProfileType,
	})
}
