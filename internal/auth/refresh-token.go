package auth

import (
	"github.com/gofiber/fiber/v2"
	"github.com/witpeek/helpers/responses"
	"github.com/witpeek/helpers/validations"
	"github.com/witpeek/helpers/validator"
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
func (h *Handler) RefreshTokenHandler(ctx *fiber.Ctx) error {
	var req RefreshTokenRequest
	if err := validations.ReadJSON(ctx, &req); err != nil {
		return responses.BadRequest(ctx, err)
	}

	v := validator.New()
	validateRefreshTokenRequest(v, &req)
	if !v.Valid() {
		return responses.ValidationFailed(ctx, v.Errors)
	}
	payload, err := h.Deps.TokenMaker.GetAccessTokenPayload(req.AccessToken)
	if err != nil {
		return responses.InvalidToken(ctx)
	}

	refreshToken, err := tokens.GetRefreshTokenByID(h.Deps.RedisClient, req.RefreshToken, payload.Sub)
	if err != nil {
		return responses.InvalidToken(ctx)
	}

	err = tokens.DeleteRefreshTokenByTokenID(h.Deps.RedisClient, refreshToken.Token)
	if err != nil {
		return responses.ServerError(ctx, err)
	}

	newRefreshToken, err := tokens.CreateRefreshToken(h.Deps.RedisClient, payload.Sub, h.Deps.Config.RefreshTokenTTL)
	if err != nil {
		return responses.ServerError(ctx, err)
	}
	newAccessToken, _, err := h.Deps.TokenMaker.CreateToken(payload.Sub, h.Deps.Config.AccessTokenTTL)

	return responses.OKResponse(ctx, RefreshTokenResponse{
		AccessToken:  newAccessToken,
		RefreshToken: newRefreshToken.Token,
	})
}
