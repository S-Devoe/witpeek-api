package trustedcontacts

import (
	"context"
	"strings"

	"github.com/gofiber/fiber/v3"
	"github.com/witpeek/helpers/constants"
	"github.com/witpeek/helpers/responses"
	"github.com/witpeek/helpers/validator"
	redisx "github.com/witpeek/infra/redis"
	tokenizer "github.com/witpeek/internal/auth_token"
	db "github.com/witpeek/internal/db/sqlc"
	"github.com/witpeek/internal/middleware"
)

// @Summary Remove a trusted contact
// @Description Removes a user from the logged-in user's trusted contacts
// @Tags trusted-contacts
// @Produce json
// @Param id path string true "User ID of the contact to remove"
// @Success 200 {object} MessageResponse
// @Security BearerAuth
// @Router /trusted-contacts/{id} [delete]
func (h *Handler) RemoveTrustedContactHandler(c fiber.Ctx) error {
	accessTokenPayload := c.Locals(middleware.AuthorizationPayloadKey).(*tokenizer.Payload)
	userID := accessTokenPayload.Sub
	contactID := c.Params("id")

	v := validator.New()
	v.Check(strings.TrimSpace(contactID) != "", "contact ID is required")
	if !v.Valid() {
		return responses.ValidationFailed(c, v.Errors)
	}

	goCtx, cancel := context.WithTimeout(context.Background(), constants.DefaultContextTimeout)
	defer cancel()

	removed, err := h.Deps.Store.RemoveTrustedContact(goCtx, db.RemoveTrustedContactParams{
		UserID:    userID,
		ContactID: contactID,
	})
	if err != nil {
		h.Deps.Logger.PrintError(err, map[string]string{
			"error":   err.Error(),
			"message": "failed to remove trusted contact",
		})
		return responses.ServerError(c, err)
	}

	// Only touch the count if a row was actually removed, and recount rather
	// than decrement so concurrent requests can't make it drift.
	if removed > 0 {
		err = h.Deps.Store.RecalculateTrustedContactCounts(goCtx, []string{userID})
		if err != nil {
			h.Deps.Logger.PrintError(err, map[string]string{
				"error":   err.Error(),
				"message": "failed to update trusted contact count",
			})
		}
	}

	// Invalidate user profile cache
	if h.Deps.RedisClient != nil {
		h.Deps.RedisClient.Client.Del(goCtx, redisx.UserProfileKey(userID))
		redisx.InvalidatePatternKeys(goCtx, h.Deps.RedisClient.Client, redisx.UserProfileViewerPattern(userID))
		// The caller's cached view of the contact's profile carries isTrustedContact.
		h.Deps.RedisClient.Client.Del(goCtx, redisx.UserProfileViewerKey(contactID, userID))
	}

	return responses.OKResponse(c, &MessageResponse{
		Message: "Trusted contact removed successfully",
	})
}
