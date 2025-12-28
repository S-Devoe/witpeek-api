package auth

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/witpeek/helpers"
	"github.com/witpeek/helpers/constants"
	"github.com/witpeek/helpers/responses"
	"github.com/witpeek/helpers/validations"
	"github.com/witpeek/helpers/validator"
	twiliosender "github.com/witpeek/infra/twilio"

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
	fullPhoneNumber := fmt.Sprintf("%s%s", req.CountryDialCode, req.PhoneNumber)

	user, err := users.GetUserByFullPhoneNumberHelper(h.Deps.Store, fullPhoneNumber)
	if err != nil {
		if strings.HasPrefix(err.Error(), users.UserNotFoundConst) {
			return responses.NotFound(ctx, fmt.Sprintf("User with phone number %s not found", fullPhoneNumber))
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

	aToken, _, err := h.Deps.TokenMaker.CreateToken(user.ID, h.Deps.Config.AccessTokenTTL)
	if err != nil {
		h.Deps.Logger.PrintError(err, map[string]string{
			"error":   err.Error(),
			"message": fmt.Sprintf("Error creating access token for user %s", user.ID),
		})
		return responses.ServerError(ctx, err)
	}
	return responses.OKResponse(ctx, &LoginResponse{
		AccessToken:  aToken,
		RefreshToken: "",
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

	fullPhoneNumber := fmt.Sprintf("%s%s", req.CountryDialCode, req.PhoneNumber)
	existingUser, err := users.GetUserByFullPhoneNumberHelper(h.Deps.Store, fullPhoneNumber)
	if err != nil {
		if strings.HasPrefix(err.Error(), users.UserNotFoundConst) {
			return responses.NotFound(ctx, fmt.Sprintf("User with this phone number (%s) not found", fullPhoneNumber))
		}
		return responses.ServerError(ctx, err)
	}

	if !existingUser.IsPhoneNumberVerified {
		token, err := tokens.ResendToken(h.Deps.Store, existingUser.ID, helpers.DefaultTokenTTL, helpers.TokenScopeActivation, helpers.DefaultTokenLength)
		if err != nil {
			h.Deps.Logger.PrintError(err, map[string]string{
				"error":   err.Error(),
				"message": "error generating activation OTP token",
			})
			return responses.RateLimitExceeded(ctx, err.Error())
		}

		twilioErr := h.Deps.Twilio.SendOTP(fullPhoneNumber, token.Plaintext, twiliosender.CodeTypeVerification)
		if twilioErr != nil {
			h.Deps.Logger.PrintError(twilioErr, map[string]string{
				"error":   twilioErr.Error(),
				"message": "error sending OTP via Twilio",
			})
			return responses.ServerError(ctx, fmt.Errorf("internal server error"))
		}
		return responses.BadRequest(ctx, fmt.Errorf("phone number %s is not verified, OTP resent", fullPhoneNumber))
	}

	token, err := tokens.ResendToken(h.Deps.Store, existingUser.ID, helpers.DefaultTokenTTL, helpers.TokenScopeLogin, helpers.DefaultTokenLength)
	if err != nil {
		h.Deps.Logger.PrintError(err, map[string]string{
			"error":   err.Error(),
			"message": "error generating login OTP token",
		})
		return responses.RateLimitExceeded(ctx, err.Error())
	}

	// log.Println("Generated OTP token:", token.Plaintext)

	twilioErr := h.Deps.Twilio.SendOTP(fullPhoneNumber, token.Plaintext, twiliosender.CodeTypeLogin)
	if twilioErr != nil {
		h.Deps.Logger.PrintError(twilioErr, map[string]string{
			"error":   twilioErr.Error(),
			"message": "error sending OTP via Twilio",
		})
		return responses.ServerError(ctx, fmt.Errorf("twilio send OTP error: %s", twilioErr.Error()))
	}

	return responses.OKResponse(ctx,
		&RequestLoginOtpResponse{
			Message: fmt.Sprintf("Login OTP sent successfully to %s", fullPhoneNumber),
		})
}

type VerifyUserPhoneNumberResponse struct {
	AccessToken  string             `json:"accessToken"`
	RefreshToken string             `json:"refreshToken"`
	User         users.UserResponse `json:"user"`
}

// @Accept json
// @Summary Verify User by Phone Number
// @Description Verifies the user's phone number using the provided OTP
// @Tags auth
// @Produce json
// @Param body body VerifyUserByPhoneNumberRequest true "Phone number, country dial code, and OTP for verification"
// @Success 200 {object} LoginResponse "User verified successfully"
// @Router /auth/verify [post]
func (h *Handler) VerifyUserByPhoneNumberHandler(ctx *fiber.Ctx) error {
	req := new(VerifyUserByPhoneNumberRequest)
	if err := validations.ReadJSON(ctx, &req); err != nil {
		return responses.BadRequest(ctx, err)
	}

	v := validator.New()
	validateVerifyUserByPhoneNumberRequest(v, req)
	if !v.Valid() {
		return responses.ValidationFailed(ctx, v.Errors)
	}

	fullPhoneNumber := fmt.Sprintf("%s%s", req.CountryDialCode, req.PhoneNumber)
	existingUser, err := users.GetUserByFullPhoneNumberHelper(h.Deps.Store, fullPhoneNumber)
	if err != nil {
		if strings.HasPrefix(err.Error(), users.UserNotFoundConst) {
			return responses.NotFound(ctx, fmt.Sprintf("User with this phone number (%s) not found", fullPhoneNumber))
		}
		return responses.ServerError(ctx, err)
	}

	if existingUser.IsPhoneNumberVerified {
		return responses.BadRequest(ctx, fmt.Errorf("phone number %s is already verified", fullPhoneNumber))
	}

	isValid, err := tokens.IsTokenValid(h.Deps.Store, existingUser.ID, helpers.TokenScopeActivation, req.Otp)
	if !isValid || err != nil {
		h.Deps.Logger.PrintInfo("Error validating OTP", map[string]string{
			"error":   err.Error(),
			"message": fmt.Sprintf("%s provided an invalid or expired OTP for account activation", fullPhoneNumber),
		})
		return responses.BadRequest(ctx, errors.New("invalid or expired OTP provided"))
	}

	goCtx, cancel := context.WithTimeout(context.Background(), constants.DefaultContextTimeout)
	defer cancel()

	user, err := h.Deps.Store.VerifyUserByPhoneNumber(goCtx, fullPhoneNumber)
	if err != nil {
		h.Deps.Logger.PrintError(err, map[string]string{
			"error":   err.Error(),
			"message": fmt.Sprintf("Error verifying user with phone number %s", fullPhoneNumber),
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

	return responses.OKResponse(ctx, &VerifyUserPhoneNumberResponse{
		AccessToken:  aToken,
		RefreshToken: "",
		User: users.UserResponse{
			ID:                    user.ID,
			Name:                  helpers.PGTextToStringOrNil(user.Name),
			PhoneNumber:           user.PhoneNumber,
			CountryDialCode:       user.CountryDialCode,
			Country:               user.Country,
			FullPhoneNumber:       user.FullPhoneNumber,
			ImageUrl:              helpers.PGTextToStringOrNil(user.ImageUrl),
			Email:                 helpers.PGTextToStringOrNil(user.Email),
			IsPhoneNumberVerified: user.IsPhoneNumberVerified,
			IsSuspended:           user.IsSuspended,
			CreatedAt:             user.CreatedAt,
			UpdatedAt:             user.UpdatedAt,
			FirstName:             helpers.PGTextToStringOrNil(user.FirstName),
			LastName:              helpers.PGTextToStringOrNil(user.LastName),
			Username:              helpers.PGTextToStringOrNil(user.Username),
			ProfileType:           user.ProfileType,
		},
	})
}
