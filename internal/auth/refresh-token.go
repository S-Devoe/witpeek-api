package auth

import (
	"github.com/gofiber/fiber/v3"
	"github.com/witpeek/helpers/responses"
	"github.com/witpeek/helpers/validations"
	"github.com/witpeek/helpers/validator"
	redisx "github.com/witpeek/infra/redis"
	"github.com/witpeek/internal/tokens"
)

type RefreshTokenRequest struct {
	RefreshToken string `json:"refreshToken"`
	AccessToken  string `json:"accessToken"`
}

type RefreshTokenResponse struct {
	AccessToken  string `json:"accessToken"`
	RefreshToken string `json:"refreshToken"`
}

// @Accept json
// @Summary Refresh token endpoint
// @Description Refreshes logged in user's access token using a valid refresh token
// @Tags auth
// @Produce json
// @Param body body RefreshTokenRequest true "Refresh token and access token"
// @Success 200 {object} RefreshTokenResponse "Tokens refreshed successfully"
// @Router /auth/refresh-token [post]
func (h *Handler) RefreshTokenHandler(ctx fiber.Ctx) error {
	var req RefreshTokenRequest
	if err := validations.ReadJSON(ctx, &req); err != nil {
		return responses.BadRequest(ctx, err)
	}

	v := validator.New()
	validateRefreshTokenRequest(v, &req)
	if !v.Valid() {
		return responses.ValidationFailed(ctx, v.Errors)
	}
	// The access token is only used to recover the user id here, so an expired
	// one is fine — VerifyTokenIgnoringExpiry verifies the signature but ignores
	// expiry. The refresh token is the credential that authorizes new tokens.
	payload, err := h.Deps.TokenMaker.VerifyTokenIgnoringExpiry(req.AccessToken)
	if err != nil {
		return responses.InvalidToken(ctx)
	}

	// Consume the refresh token atomically: it must exist, belong to this user
	// and not be revoked/expired. It is single-use, and because the read and
	// delete are one Redis operation, a replay (even a concurrent one) fails.
	if _, err := tokens.ConsumeRefreshToken(h.Deps.RedisClient, req.RefreshToken, payload.Sub); err != nil {
		return responses.InvalidToken(ctx)
	}

	// Defense in depth: a deleted account can't refresh (its refresh tokens
	// are revoked at deletion, but check the marker too).
	if redisx.IsUserDeleted(ctx.Context(), h.Deps.RedisClient.Client, payload.Sub) {
		return responses.InvalidToken(ctx)
	}

	newRefreshToken, err := tokens.CreateRefreshToken(h.Deps.RedisClient, payload.Sub, h.Deps.Config.RefreshTokenTTL)
	if err != nil {
		return responses.ServerError(ctx, err)
	}

	newAccessToken, _, err := h.Deps.TokenMaker.CreateToken(payload.Sub, h.Deps.Config.AccessTokenTTL)
	if err != nil {
		return responses.ServerError(ctx, err)
	}

	return responses.OKResponse(ctx, RefreshTokenResponse{
		AccessToken:  newAccessToken,
		RefreshToken: newRefreshToken.Token,
	})
}
