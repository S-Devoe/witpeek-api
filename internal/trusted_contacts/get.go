package trustedcontacts

import (
	"context"
	"fmt"

	"github.com/gofiber/fiber/v2"
	"github.com/witpeek/helpers"
	"github.com/witpeek/helpers/constants"
	"github.com/witpeek/helpers/responses"
	"github.com/witpeek/helpers/validations"
	tokenizer "github.com/witpeek/internal/auth_token"
	db "github.com/witpeek/internal/db/sqlc"
	"github.com/witpeek/internal/middleware"
)

// @Summary Get trusted contacts
// @Description Gets the logged-in user's trusted contacts with cursor-based pagination
// @Tags trusted-contacts
// @Produce json
// @Param cursor query string false "Cursor for pagination"
// @Success 200 {object} TrustedContactsListResponse
// @Security BearerAuth
// @Router /trusted-contacts [get]
func (h *Handler) GetTrustedContactsHandler(c *fiber.Ctx) error {
	accessTokenPayload := c.Locals(middleware.AuthorizationPayloadKey).(*tokenizer.Payload)
	userID := accessTokenPayload.Sub

	cursor := c.Query("cursor", "")
	limit := 20

	if cursor != "" && !validations.IsValidULID(cursor) {
		return responses.BadRequest(c, fmt.Errorf("invalid cursor"))
	}

	goCtx, cancel := context.WithTimeout(context.Background(), constants.DefaultContextTimeout)
	defer cancel()

	contacts, err := h.Deps.Store.GetTrustedContacts(goCtx, db.GetTrustedContactsParams{
		UserID: userID,
		Cursor: cursor,
		Limit:  int32(limit) + 1,
	})
	if err != nil {
		h.Deps.Logger.PrintError(err, map[string]string{
			"error":   err.Error(),
			"message": "failed to get trusted contacts",
		})
		return responses.ServerError(c, err)
	}

	hasMore := len(contacts) > limit
	if hasMore {
		contacts = contacts[:limit]
	}

	result := make([]TrustedContactResponse, 0, len(contacts))
	for _, tc := range contacts {
		result = append(result, TrustedContactResponse{
			ID:                 tc.ID,
			ContactID:          tc.ContactID,
			ContactName:        helpers.PGTextToStringOrNil(tc.ContactName),
			ContactUsername:    helpers.PGTextToStringOrNil(tc.ContactUsername),
			ContactImageUrl:    helpers.PGTextToStringOrNil(tc.ContactImageUrl),
			ContactProfileType: tc.ContactProfileType,
			CreatedAt:          tc.CreatedAt,
		})
	}

	nextCursor := ""
	if hasMore && len(result) > 0 {
		nextCursor = result[len(result)-1].ID
	}

	return responses.OKResponse(c, TrustedContactsListResponse{
		Results:    result,
		HasMore:    hasMore,
		NextCursor: nextCursor,
	})
}
