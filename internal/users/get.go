package users

import (
	"context"
	"errors"

	"github.com/gofiber/fiber/v2"
	tokenizer "github.com/witpeek/internal/auth_token"
	db "github.com/witpeek/internal/db/sqlc"
	"github.com/witpeek/internal/helpers/constants"
	"github.com/witpeek/internal/helpers/responses"
	"github.com/witpeek/internal/middleware"
)

// @Accept json
// @Summary Get Logged-in User
// @Description Retrieves the profile of the currently logged-in user
// @Tags users
// @Produce json
// @Success 200 {object} UserResponse "User profile retrieved successfully"
// @Security BearerAuth
// @Router /users/profile [get]
func (h *Handler) GetLoggedInUserHandler(c *fiber.Ctx) error {
	accessTokenPayload := c.Locals(middleware.AuthorizationPayloadKey).(*tokenizer.Payload)

	goCtx, cancel := context.WithTimeout(context.Background(), constants.DefaultContextTimeout)
	defer cancel()
	user, err := h.Deps.Store.GetUserByID(goCtx, accessTokenPayload.Sub)

	if err != nil {
		h.Deps.Logger.PrintError(err, map[string]string{
			"error":   err.Error(),
			"message": "Error retrieving user profile",
		})
		if errors.Is(err, db.ErrRecordNotFound) {
			return responses.NotFound(c, "User not found")
		}
		return responses.ServerError(c, err)
	}
	return responses.OKResponse(c, ToUserResponse(user))
}
