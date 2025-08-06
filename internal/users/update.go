package users

import (
	"context"

	"github.com/gofiber/fiber/v2"
	tokenizer "github.com/witpeek/internal/auth_token"
	db "github.com/witpeek/internal/db/sqlc"
	"github.com/witpeek/internal/helpers"
	"github.com/witpeek/internal/helpers/constants"
	"github.com/witpeek/internal/helpers/responses"
	"github.com/witpeek/internal/helpers/validations"
	"github.com/witpeek/internal/helpers/validator"
	"github.com/witpeek/internal/middleware"
)

// @Accept json
// @Summary Update logged-in user's name and image
// @Description Updates the profile of the currently logged-in user
// @Tags users
// @Produce json
// @Param body body UpdateUserRequest true "User details for profile update"
// @Success 200 {object} UserResponse "User profile updated successfully"
// @Security BearerAuth
// @Router /users/profile [patch]
func (h *Handler) UpdateUserHandler(ctx *fiber.Ctx) error {
	accessTokenPayload := ctx.Locals(middleware.AuthorizationPayloadKey).(*tokenizer.Payload)
	var req UpdateUserRequest

	if err := validations.ReadJSON(ctx, &req); err != nil {
		return responses.BadRequest(ctx, err)
	}

	v := validator.New()
	validateUpdateUserRequest(v, &req)
	if !v.Valid() {
		return responses.ValidationFailed(ctx, v.Errors)
	}

	arg := db.UpdateUserProfileParams{
		ID:       accessTokenPayload.Sub,
		Name:     helpers.StringOrNilToPGText(req.Name),
		ImageUrl: helpers.StringOrNilToPGText(req.ImageUrl),
	}

	goCtx, cancel := context.WithTimeout(context.Background(), constants.DefaultContextTimeout)
	defer cancel()

	updatedUser, err := h.Deps.Store.UpdateUserProfile(goCtx, arg)
	if err != nil {
		return responses.ServerError(ctx, err)
	}

	return responses.OKResponse(ctx, ToUserResponse(updatedUser))
}
