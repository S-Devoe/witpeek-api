package users

import (
	"context"
	"fmt"
	"strings"

	"github.com/gofiber/fiber/v3"
	"github.com/witpeek/helpers"
	"github.com/witpeek/helpers/constants"
	"github.com/witpeek/helpers/responses"
	"github.com/witpeek/helpers/validator"
	tokenizer "github.com/witpeek/internal/auth_token"
	db "github.com/witpeek/internal/db/sqlc"
	"github.com/witpeek/internal/livestream"
	"github.com/witpeek/internal/middleware"
)

// @Accept json
// @Summary Search users
// @Description Searches users by name or username. Returns each user's id, name,
// @Description username, image, country, profile type, whether the current user
// @Description follows them, and their live status.
// @Tags users
// @Produce json
// @Param q query string true "Search term (matched against name and username)"
// @Param limit query int false "Number of users to retrieve (default: 10, max: 100)"
// @Param page query int false "Page number for pagination (default: 1)"
// @Security BearerAuth
// @Router /users/search [get]
func (h *Handler) SearchUsersHandler(c fiber.Ctx) error {
	accessTokenPayload := c.Locals(middleware.AuthorizationPayloadKey).(*tokenizer.Payload)
	currentUserID := accessTokenPayload.Sub

	var query SearchUsersQuery
	if err := c.Bind().Query(&query); err != nil {
		return responses.BadRequest(c, fmt.Errorf("invalid query parameters: %w", err))
	}

	v := validator.New()
	validateSearchUsersQuery(v, &query)
	if !v.Valid() {
		return responses.ValidationFailed(c, v.Errors)
	}

	searchTerm := strings.TrimSpace(query.Query)

	goCtx, cancel := context.WithTimeout(context.Background(), constants.DefaultContextTimeout)
	defer cancel()

	count, err := h.Deps.Store.SearchUsersCount(goCtx, db.SearchUsersCountParams{
		CurrentUserID: currentUserID,
		Query:         helpers.StringToPGText(searchTerm),
	})
	if err != nil {
		h.Deps.Logger.PrintError(err, map[string]string{
			"error":   err.Error(),
			"message": "Error counting search results",
		})
		return responses.ServerError(c, err)
	}

	paginationParams, err := helpers.GetPaginationParamsWithCap(c, int(count))
	if err != nil {
		return responses.BadRequest(c, fmt.Errorf("invalid pagination parameters: %w", err))
	}

	users, err := h.Deps.Store.SearchUsers(goCtx, db.SearchUsersParams{
		CurrentUserID: currentUserID,
		Query:         helpers.StringToPGText(searchTerm),
		Limit:         paginationParams.Limit,
		Offset:        paginationParams.Offset,
	})
	if err != nil {
		h.Deps.Logger.PrintError(err, map[string]string{
			"error":   err.Error(),
			"message": "Error searching users",
		})
		return responses.ServerError(c, err)
	}

	// Batch-fetch live status for the returned users.
	userIDs := make([]string, len(users))
	for i, user := range users {
		userIDs[i] = user.ID
	}

	liveUsers := make(map[string]string)
	if h.Deps.RedisClient != nil && len(userIDs) > 0 {
		var liveErr error
		liveUsers, liveErr = livestream.GetUsersLiveStatusForViewer(goCtx, h.Deps.RedisClient.Client, h.Deps.Store, currentUserID, userIDs)
		if liveErr != nil {
			h.Deps.Logger.PrintError(liveErr, map[string]string{
				"error":   liveErr.Error(),
				"message": "Error retrieving live status for search results",
			})
			// Don't fail the request, just continue without live status.
		}
	}

	results := make([]SearchUserResponse, len(users))
	for i, user := range users {
		streamID, isLive := liveUsers[user.ID]
		results[i] = ToSearchUserResponse(user, isLive, streamID)
	}

	return responses.SendPaginatedResponse(c, fiber.StatusOK, results, paginationParams.Page, paginationParams.Limit, paginationParams.MaxPages, "Users fetched successfully")
}
