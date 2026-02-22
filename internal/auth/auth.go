package auth

import (
	"context"
	"errors"
	"fmt"
	"strings"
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
	"github.com/witpeek/internal/users"
)

type LoginResponse struct {
	AccessToken  string                         `json:"accessToken"`
	RefreshToken string                         `json:"refreshToken"`
	User         users.UserResponseWithLocation `json:"user"`
}

// @Accept json
// @Summary Verify Login OTP
// @Description Verifies the user's login OTP
// @Tags auth
// @Produce json
// @Param body body VerifyLoginOtpRequest true "Phone number, country dial code, and OTP for login verification"
// @Success 200 {object} LoginResponse "User verified successfully"
// @Router /auth/verify-login-otp [post]
func (h *Handler) ValidateLoginOtpHandler(ctx *fiber.Ctx) error {
	var req = new(VerifyLoginOtpRequest)
	if err := validations.ReadJSON(ctx, &req); err != nil {
		return responses.BadRequest(ctx, err)

	}

	v := validator.New()
	validateVerifyLoginOtpRequest(v, req)
	if !v.Valid() {
		return responses.ValidationFailed(ctx, v.Errors)
	}

	user, err := users.GetUserByEmailHelper(h.Deps.Store, req.Email)
	if err != nil {
		if strings.HasPrefix(err.Error(), users.UserNotFoundConst) {
			return responses.NotFound(ctx, fmt.Sprintf("User with email %s not found", req.Email))
		}
		return responses.ServerError(ctx, err)
	}

	isValid, err := tokens.IsTokenValid(h.Deps.Store, user.ID, helpers.TokenScopeLogin, req.Otp)
	if !isValid || err != nil {
		errMsg := ""
		if err != nil {
			errMsg = err.Error()
		} else {
			errMsg = "no error returned but token invalid"
		}
		h.Deps.Logger.PrintInfo("Error validating OTP", map[string]string{
			"error":   errMsg,
			"message": fmt.Sprintf("%s provided an invalid or expired OTP for login", user.FullPhoneNumber),
		})
		return responses.BadRequest(ctx, errors.New("invalid or expired OTP"))
	}

	if req.DeviceInfo != nil {
		h.Deps.BackgroundRoutine(func() {
			bgCtx, cancel := context.WithTimeout(context.Background(), constants.DefaultContextTimeout)
			defer cancel()
			id, err := helpers.GenerateULID()
			if err != nil {
				h.Deps.Logger.PrintError(err, map[string]string{
					"user_id":      user.ID,
					"device_token": req.DeviceInfo.DeviceToken,
					"action":       "generate_ulid_for_device_registration",
					"message":      "Error generating ULID for device registration after login",
				})
				return
			}
			_, err = h.Deps.Store.RegisterDeviceToken(bgCtx, db.RegisterDeviceTokenParams{
				ID:          id.String(),
				UserID:      user.ID,
				DeviceToken: req.DeviceInfo.DeviceToken,
				DeviceType:  req.DeviceInfo.DeviceType,
				DeviceID:    helpers.StringToPGText(req.DeviceInfo.DeviceID),
				DeviceName:  helpers.StringToPGText(req.DeviceInfo.DeviceName),
				AppVersion:  helpers.StringToPGText(req.DeviceInfo.AppVersion),
				OsVersion:   helpers.StringToPGText(req.DeviceInfo.OSVersion),
			})
			if err != nil {
				h.Deps.Logger.PrintError(err, map[string]string{
					"user_id":      user.ID,
					"device_token": req.DeviceInfo.DeviceToken,
					"action":       "register_device_after_login",
					"message":      "Error registering device after login",
				})
			}
		})
	}

	aToken, _, err := h.Deps.TokenMaker.CreateToken(user.ID, h.Deps.Config.AccessTokenTTL)
	if err != nil {
		h.Deps.Logger.PrintError(err, map[string]string{
			"error":   err.Error(),
			"message": fmt.Sprintf("Error creating access token for user %s", user.ID),
		})
		return responses.ServerError(ctx, err)
	}

	refreshToken, err := tokens.CreateRefreshToken(h.Deps.RedisClient, user.ID, h.Deps.Config.RefreshTokenTTL)
	if err != nil {
		h.Deps.Logger.PrintError(err, map[string]string{
			"error":   err.Error(),
			"message": fmt.Sprintf("Error creating refresh token for user %s", user.ID),
		})
		return responses.ServerError(ctx, err)
	}

	return responses.OKResponse(ctx, &LoginResponse{
		AccessToken:  aToken,
		RefreshToken: refreshToken.Token,
		User:         user,
	})
}

type RequestLoginOtpResponse struct {
	Message string `json:"message"`
}

// @Accept json
// @Summary Request Login OTP
// @Description Requests a one-time password (OTP) for user login
// @Tags auth
// @Produce json
// @Success 200 {object} RequestLoginOtpResponse "Login OTP sent successfully"
// @Param body body LoginOtpRequest true "Phone number and country dial code for login OTP"
// @Router /auth/request-login-otp [post]
func (h *Handler) RequestLoginOtpHandler(ctx *fiber.Ctx) error {
	var req = new(LoginOtpRequest)
	if err := validations.ReadJSON(ctx, &req); err != nil {
		return responses.BadRequest(ctx, err)

	}

	v := validator.New()
	validateLoginOtpRequest(v, req)
	if !v.Valid() {
		return responses.ValidationFailed(ctx, v.Errors)
	}

	existingUser, err := users.GetUserByEmailHelper(h.Deps.Store, req.Email)
	if err != nil {
		if strings.HasPrefix(err.Error(), users.UserNotFoundConst) {
			return responses.NotFound(ctx, fmt.Sprintf("User with this email (%s) not found", req.Email))
		}
		return responses.ServerError(ctx, err)
	}

	if !existingUser.IsAccountVerified {
		token, err := tokens.ResendToken(h.Deps.Store, existingUser.ID, helpers.DefaultTokenTTL, helpers.TokenScopeActivation, helpers.DefaultTokenLength)
		if err != nil {
			h.Deps.Logger.PrintError(err, map[string]string{
				"error":   err.Error(),
				"message": "error generating activation OTP token",
			})
			return responses.RateLimitExceeded(ctx, err.Error())
		}

		data := map[string]string{
			"Email": req.Email,
			"OTP":   token.Plaintext,
			"Year":  fmt.Sprintf("%d", time.Now().Year()),
		}

		plainText := fmt.Sprintf("Hi %s,\n\nYour OTP for activating your NexPeek account is: %s\n\nThis OTP is valid for %d minutes.\n\nThank you,\nNexPeek Team", req.Email, token.Plaintext, int(helpers.DefaultTokenTTL.Minutes()))

		err = h.Deps.Mailer.SendEmail(req.Email, "Activate Your NexPeek Account", mailer.TemplateActivateAccountMail, data, plainText)

		if err != nil {
			h.Deps.Logger.PrintError(err, map[string]string{
				"error":   err.Error(),
				"message": "error sending activation email",
			})
		}

		return responses.BadRequest(ctx, fmt.Errorf("email %s is not verified, OTP resent", req.Email))
	}

	token, err := tokens.ResendToken(h.Deps.Store, existingUser.ID, helpers.DefaultTokenTTL, helpers.TokenScopeLogin, helpers.DefaultTokenLength)
	if err != nil {
		h.Deps.Logger.PrintError(err, map[string]string{
			"error":   err.Error(),
			"message": "error generating login OTP token",
		})
		return responses.RateLimitExceeded(ctx, err.Error())
	}

	emailPlainText := fmt.Sprintf("Hi %s,\n\nYour OTP for logging into your NexPeek account is: %s\n\nThis OTP is valid for %d minutes.\n\nThank you,\nNexPeek Team", req.Email, token.Plaintext, int(helpers.DefaultTokenTTL.Minutes()))

	emailData := map[string]string{
		"Email": req.Email,
		"OTP":   token.Plaintext,
		"Year":  fmt.Sprintf("%d", time.Now().Year()),
	}

	err = h.Deps.Mailer.SendEmail(req.Email, "Your NexPeek Login OTP", mailer.TemplateLoginOtpMail, emailData, emailPlainText)
	if err != nil {
		h.Deps.Logger.PrintError(err, map[string]string{
			"error":   err.Error(),
			"message": "error sending login OTP email",
		})
		return responses.ServerError(ctx, fmt.Errorf("failed to send login OTP to %s", req.Email))
	}
	return responses.OKResponse(ctx,
		&RequestLoginOtpResponse{
			Message: fmt.Sprintf("Login OTP sent successfully to %s", req.Email),
		})
}

type VerifyUserEmailResponse struct {
	AccessToken  string             `json:"accessToken"`
	RefreshToken string             `json:"refreshToken"`
	User         users.UserResponse `json:"user"`
}

// @Accept json
// @Summary Verify User by Phone Number
// @Description Verifies the user's phone number using the provided OTP
// @Tags auth
// @Produce json
// @Param body body VerifyUserByEmailRequest true "Phone number, country dial code, and OTP for verification"
// @Success 200 {object} LoginResponse "User verified successfully"
// @Router /auth/verify [post]
func (h *Handler) VerifyUserByEmailHandler(ctx *fiber.Ctx) error {
	req := new(VerifyUserByEmailRequest)
	if err := validations.ReadJSON(ctx, &req); err != nil {
		return responses.BadRequest(ctx, err)
	}

	v := validator.New()
	validateVerifyUserByEmailRequest(v, req)
	if !v.Valid() {
		return responses.ValidationFailed(ctx, v.Errors)
	}

	email := req.Email
	existingUser, err := users.GetUserByEmailHelper(h.Deps.Store, email)
	if err != nil {
		if strings.HasPrefix(err.Error(), users.UserNotFoundConst) {
			return responses.NotFound(ctx, fmt.Sprintf("User with this email (%s) not found", email))
		}
		return responses.ServerError(ctx, err)
	}

	if existingUser.IsAccountVerified {
		return responses.BadRequest(ctx, fmt.Errorf("email %s is already verified", email))
	}

	isValid, err := tokens.IsTokenValid(h.Deps.Store, existingUser.ID, helpers.TokenScopeActivation, req.Otp)
	if !isValid || err != nil {
		h.Deps.Logger.PrintInfo("Error validating OTP", map[string]string{
			"error":   err.Error(),
			"message": fmt.Sprintf("%s provided an invalid or expired OTP for account activation", email),
		})
		return responses.BadRequest(ctx, errors.New("invalid or expired OTP provided"))
	}

	goCtx, cancel := context.WithTimeout(context.Background(), constants.DefaultContextTimeout)
	defer cancel()

	userEmail := helpers.StringToPGText(email)
	user, err := h.Deps.Store.VerifyUserByEmail(goCtx, userEmail)
	if err != nil {
		h.Deps.Logger.PrintError(err, map[string]string{
			"error":   err.Error(),
			"message": fmt.Sprintf("Error verifying user with email %s", email),
		})
		return responses.ServerError(ctx, err)
	}

	aToken, _, err := h.Deps.TokenMaker.CreateToken(user.ID, h.Deps.Config.AccessTokenTTL)
	if err != nil {
		h.Deps.Logger.PrintError(err, map[string]string{
			"error":   err.Error(),
			"message": fmt.Sprintf("Error creating access token for user %s", user.ID),
		})
		return responses.ServerError(ctx, err)
	}

	return responses.OKResponse(ctx, &VerifyUserEmailResponse{
		AccessToken:  aToken,
		RefreshToken: "",
		User: users.UserResponse{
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
		},
	})

}
