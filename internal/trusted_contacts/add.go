package trustedcontacts

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/gofiber/fiber/v3"
	"github.com/witpeek/helpers"
	"github.com/witpeek/helpers/constants"
	"github.com/witpeek/helpers/responses"
	"github.com/witpeek/helpers/validator"
	redisx "github.com/witpeek/infra/redis"
	tokenizer "github.com/witpeek/internal/auth_token"
	db "github.com/witpeek/internal/db/sqlc"
	"github.com/witpeek/internal/middleware"
	"github.com/witpeek/internal/users"
)

// @Summary Add a trusted contact
// @Description Adds a user to the logged-in user's trusted contacts
// @Tags trusted-contacts
// @Produce json
// @Param id path string true "User ID of the contact to add"
// @Success 201 {object} MessageResponse
// @Security BearerAuth
// @Router /trusted-contacts/{id} [post]
func (h *Handler) AddTrustedContactHandler(c fiber.Ctx) error {
	accessTokenPayload := c.Locals(middleware.AuthorizationPayloadKey).(*tokenizer.Payload)
	userID := accessTokenPayload.Sub
	contactID := c.Params("id")

	v := validator.New()
	v.Check(strings.TrimSpace(contactID) != "", "contact ID is required")
	if !v.Valid() {
		return responses.ValidationFailed(c, v.Errors)
	}

	if userID == contactID {
		return responses.BadRequest(c, fmt.Errorf("you cannot add yourself as a trusted contact"))
	}

	goCtx, cancel := context.WithTimeout(context.Background(), constants.DefaultContextTimeout)
	defer cancel()

	// Verify the contact user exists
	_, uErr := users.GetUserByIDCached(h.Deps, contactID)
	if uErr != nil {
		if strings.HasPrefix(uErr.Error(), users.UserNotFoundConst) {
			return responses.NotFound(c, "User not found")
		}
		return responses.ServerError(c, uErr)
	}

	// Check current count against limit
	count, err := h.Deps.Store.GetTrustedContactCount(goCtx, userID)
	if err != nil {
		return responses.ServerError(c, err)
	}
	if count >= MaxTrustedContacts {
		return responses.BadRequest(c, fmt.Errorf("you have reached the maximum of %d trusted contacts", MaxTrustedContacts))
	}

	id, err := helpers.GenerateULID()
	if err != nil {
		return responses.ServerError(c, err)
	}

	// ON CONFLICT DO NOTHING — returns nil row if already exists
	result, err := h.Deps.Store.AddTrustedContact(goCtx, db.AddTrustedContactParams{
		ID:        id.String(),
		UserID:    userID,
		ContactID: contactID,
	})
	// ON CONFLICT DO NOTHING returns no row when the contact already exists.
	inserted := err == nil && result.ID != ""
	if err != nil && !errors.Is(err, db.ErrRecordNotFound) {
		h.Deps.Logger.PrintError(err, map[string]string{
			"error":   err.Error(),
			"message": "failed to add trusted contact",
		})
		return responses.ServerError(c, err)
	}

	if inserted {
		// Recount instead of incrementing so concurrent adds/removes can't
		// make the stored count drift.
		err = h.Deps.Store.RecalculateTrustedContactCounts(goCtx, []string{userID})
		if err != nil {
			h.Deps.Logger.PrintError(err, map[string]string{
				"error":   err.Error(),
				"message": "failed to update trusted contact count",
			})
		}

		// Invalidate user profile cache
		if h.Deps.RedisClient != nil {
			h.Deps.RedisClient.Client.Del(goCtx, redisx.UserProfileKey(userID))
			redisx.InvalidatePatternKeys(goCtx, h.Deps.RedisClient.Client, redisx.UserProfileViewerPattern(userID))
			// The caller's cached view of the contact's profile carries isTrustedContact.
			h.Deps.RedisClient.Client.Del(goCtx, redisx.UserProfileViewerKey(contactID, userID))
		}
	}

	return responses.CreatedResponse(c, &MessageResponse{
		Message: "Trusted contact added successfully",
	})
}
