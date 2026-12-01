package users

import (
	"context"
	"errors"
	"strings"

	"github.com/gofiber/fiber/v3"
	"github.com/redis/go-redis/v9"
	"github.com/witpeek/helpers"
	"github.com/witpeek/helpers/constants"
	"github.com/witpeek/helpers/responses"
	"github.com/witpeek/helpers/validations"
	"github.com/witpeek/helpers/validator"
	redisx "github.com/witpeek/infra/redis"
	tokenizer "github.com/witpeek/internal/auth_token"
	db "github.com/witpeek/internal/db/sqlc"
	"github.com/witpeek/internal/middleware"
	"github.com/witpeek/internal/tokens"
)

type VerifyEmailChangeRequest struct {
	Otp string `json:"otp" example:"1234"`
}

// startEmailChange records newEmail as pending and sends a confirmation OTP
// to it. On failure it writes the error response and returns ok=false; the
// caller must then return err (the result of writing that response).
func (h *Handler) startEmailChange(ctx fiber.Ctx, userID, newEmail string) (ok bool, err error) {
	if h.Deps.RedisClient == nil {
		return false, responses.ServerError(ctx, errors.New("email change unavailable: redis not configured"))
	}
	goCtx, cancel := context.WithTimeout(ctx.Context(), constants.DefaultContextTimeout)
	defer cancel()

	// Don't send codes for an address another live account already uses.
	if existing, err := h.Deps.Store.GetUserByEmail(goCtx, helpers.StringToPGText(newEmail)); err == nil {
		if existing.ID != userID {
			return false, responses.Conflict(ctx, "this email is already in use")
		}
	} else if !errors.Is(err, db.ErrRecordNotFound) {
		return false, responses.ServerError(ctx, err)
	}

	token, err := tokens.ResendToken(h.Deps.Store, userID, helpers.DefaultTokenTTL, helpers.TokenScopeEmailChange, helpers.DefaultTokenLength)
	if err != nil {
		var cooldown *tokens.CooldownError
		if errors.As(err, &cooldown) {
			return false, responses.RateLimitExceeded(ctx, cooldown.Error())
		}
		return false, responses.ServerError(ctx, err)
	}

	if err := h.Deps.RedisClient.Client.Set(goCtx, redisx.PendingEmailChangeKey(userID), newEmail, helpers.DefaultTokenTTL).Err(); err != nil {
		return false, responses.ServerError(ctx, err)
	}

	if err := SendEmailChangeOtpEmail(h.Deps, newEmail, token.Plaintext); err != nil {
		h.Deps.Logger.PrintError(err, map[string]string{
			"user_id": userID,
			"action":  "send_email_change_otp",
		})
		return false, responses.ServerError(ctx, errors.New("failed to send verification code to the new email"))
	}
	return true, nil
}

// @Accept json
// @Summary Confirm a new email address
// @Description Completes an email change started with PATCH /users/me. The OTP was sent to the new address; once it is
// @Description confirmed, the account's email is replaced. Returns the updated profile.
// @Tags users
// @Produce json
// @Param body body VerifyEmailChangeRequest true "OTP sent to the new email"
// @Success 200 {object} responses.Envelope{data=users.UserResponseWithLocation} "Email updated; data is the updated profile"
// @Failure 400 {object} responses.ErrorResponse "No pending change (or it expired after 15 minutes), invalid/expired OTP, or too many wrong attempts (request a new code)"
// @Failure 401 {object} responses.ErrorResponse "Missing or invalid token"
// @Failure 409 {object} responses.ErrorResponse "Email taken by another account in the meantime"
// @Failure 422 {object} responses.ErrorResponse "otp missing"
// @Security BearerAuth
// @Router /users/me/email/verify [post]
func (h *Handler) VerifyEmailChangeHandler(ctx fiber.Ctx) error {
	payload, ok := ctx.Locals(middleware.AuthorizationPayloadKey).(*tokenizer.Payload)
	if !ok || payload == nil {
		return responses.AuthRequired(ctx)
	}
	userID := payload.Sub

	var req VerifyEmailChangeRequest
	if err := validations.ReadJSON(ctx, &req); err != nil {
		return responses.BadRequest(ctx, err)
	}
	v := validator.New()
	v.Check(strings.TrimSpace(req.Otp) != "", "otp must be provided")
	if !v.Valid() {
		return responses.ValidationFailed(ctx, v.Errors)
	}
	if h.Deps.RedisClient == nil {
		return responses.ServerError(ctx, errors.New("email change unavailable: redis not configured"))
	}

	goCtx, cancel := context.WithTimeout(ctx.Context(), constants.DefaultContextTimeout)
	defer cancel()

	newEmail, err := h.Deps.RedisClient.Client.Get(goCtx, redisx.PendingEmailChangeKey(userID)).Result()
	if errors.Is(err, redis.Nil) {
		return responses.BadRequest(ctx, errors.New("no pending email change, or it has expired; request it again"))
	}
	if err != nil {
		return responses.ServerError(ctx, err)
	}

	valid, err := tokens.IsTokenValid(h.Deps.Store, userID, helpers.TokenScopeEmailChange, req.Otp)
	if !valid {
		if errors.Is(err, tokens.ErrTooManyTokenAttempts) {
			h.Deps.RedisClient.Client.Del(goCtx, redisx.PendingEmailChangeKey(userID))
			return responses.BadRequest(ctx, err)
		}
		return responses.BadRequest(ctx, errors.New("invalid or expired OTP"))
	}

	if err := h.Deps.Store.UpdateUserEmail(goCtx, db.UpdateUserEmailParams{
		ID:    userID,
		Email: helpers.StringToPGText(newEmail),
	}); err != nil {
		if db.ErrorCode(err) == db.UniqueViolation {
			return responses.Conflict(ctx, "this email is already in use")
		}
		return responses.ServerError(ctx, err)
	}

	h.Deps.RedisClient.Client.Del(goCtx, redisx.PendingEmailChangeKey(userID), redisx.UserProfileKey(userID))
	redisx.InvalidatePatternKeys(goCtx, h.Deps.RedisClient.Client, redisx.UserProfileViewerPattern(userID))

	user, err := GetUserByIdOrEmailHelper(h.Deps.Store, userID, nil)
	if err != nil {
		return responses.ServerError(ctx, err)
	}
	return responses.OKResponse(ctx, user, "email updated successfully")
}
