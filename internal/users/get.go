package users

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/gofiber/fiber/v2"
	"github.com/witpeek/helpers"
	"github.com/witpeek/helpers/constants"
	"github.com/witpeek/helpers/responses"
	"github.com/witpeek/helpers/validator"
	redisx "github.com/witpeek/infra/redis"
	tokenizer "github.com/witpeek/internal/auth_token"
	db "github.com/witpeek/internal/db/sqlc"
	"github.com/witpeek/internal/livestream"
	"github.com/witpeek/internal/middleware"
)

// @Accept json
// @Summary Get Logged-in User
// @Description Retrieves the profile of the currently logged-in user
// @Tags users
// @Produce json
// @Success 200 {object} UserResponseWithLocation "User profile retrieved successfully"
// @Security BearerAuth
// @Router /users/me [get]
func (h *Handler) GetLoggedInUserHandler(c *fiber.Ctx) error {
	accessTokenPayload := c.Locals(middleware.AuthorizationPayloadKey).(*tokenizer.Payload)

	goCtx, cancel := context.WithTimeout(context.Background(), constants.DefaultContextTimeout)
	defer cancel()
	user, err := h.Deps.Store.GetUserByIdOrEmailorFullPhoneNumber(goCtx, db.GetUserByIdOrEmailorFullPhoneNumberParams{ID: accessTokenPayload.Sub})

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

	return responses.OKResponse(c, &UserResponseWithLocation{
		ID:                    user.ID,
		Name:                  helpers.PGTextToStringOrNil(user.Name),
		PhoneNumber:           user.PhoneNumber,
		CountryDialCode:       user.CountryDialCode,
		Country:               user.Country,
		IsPhoneNumberVerified: user.IsPhoneNumberVerified,
		IsSuspended:           user.IsSuspended,
		ImageUrl:              helpers.PGTextToStringOrNil(user.ImageUrl),
		FullPhoneNumber:       user.FullPhoneNumber,
		Email:                 helpers.PGTextToStringOrNil(user.Email),
		CreatedAt:             user.CreatedAt,
		UpdatedAt:             user.UpdatedAt,
		LocationEnabled:       user.LocationEnabled,
		Latitude:              user.Latitude,
		Longitude:             user.Longitude,
		FirstName:             helpers.PGTextToStringOrNil(user.FirstName),
		LastName:              helpers.PGTextToStringOrNil(user.LastName),
		Username:              helpers.PGTextToStringOrNil(user.Username),
		ProfileType:           user.ProfileType,
	})
}

// @Accept json
// @Summary Get Users Nearby
// @Description Retrieves users nearby based on the provided latitude and longitude
// @Tags users
// @Produce json
// @Param latitude query float64 true "Latitude of the current user"
// @Param longitude query float64 true "Longitude of the current user"
// @Param limit query int false "Number of users to retrieve (default: 10, max: 100)"
// @Param page query int false "Page number for pagination (default: 1)"
// @Security BearerAuth
// @Router /users/nearby [get]
func (h *Handler) GetUsersNearbyHandler(c *fiber.Ctx) error {
	accessTokenPayload := c.Locals(middleware.AuthorizationPayloadKey).(*tokenizer.Payload)

	var query GetNearbyUsersQuery
	if err := c.QueryParser(&query); err != nil {
		return responses.BadRequest(c, fmt.Errorf("invalid query parameters: %w", err))
	}

	v := validator.New()
	validateGetUsersByLocationQuery(v, &query)
	if !v.Valid() {
		return responses.ValidationFailed(c, v.Errors)
	}

	goCtx, cancel := context.WithTimeout(context.Background(), constants.DefaultContextTimeout)
	defer cancel()

	count, err := h.Deps.Store.GetNearbyUsersCount(goCtx, db.GetNearbyUsersCountParams{
		Longitude:     query.Longitude,
		Latitude:      query.Latitude,
		Radius:        constants.DefaultRadiusRange,
		CurrentUserID: accessTokenPayload.Sub,
	})
	if err != nil {
		h.Deps.Logger.PrintError(err, map[string]string{
			"error":   err.Error(),
			"message": "Error retrieving nearby users count",
		})
		return responses.ServerError(c, err)
	}
	paginationParams, err := helpers.GetPaginationParamsWithCap(c, int(count))
	if err != nil {
		return responses.BadRequest(c, fmt.Errorf("invalid pagination parameters: %w", err))
	}

	users, err := h.Deps.Store.GetNearbyUsers(goCtx, db.GetNearbyUsersParams{
		CurrentUserID: accessTokenPayload.Sub,
		Limit:         paginationParams.Limit,
		Offset:        paginationParams.Offset,
		Longitude:     query.Longitude,
		Latitude:      query.Latitude,
		Radius:        constants.DefaultRadiusRange,
	})

	if err != nil {
		h.Deps.Logger.PrintError(err, map[string]string{
			"error":   err.Error(),
			"message": "Error retrieving nearby users",
		})
		return responses.ServerError(c, err)
	}

	// Get user IDs to check live status
	userIDs := make([]string, len(users))
	for i, user := range users {
		userIDs[i] = user.ID
	}

	// Get live status for all users in batch
	liveUsers := make(map[string]string)
	if h.Deps.RedisClient != nil {
		var liveErr error
		liveUsers, liveErr = livestream.GetUsersLiveStatus(goCtx, h.Deps.RedisClient.Client, userIDs)
		if liveErr != nil {
			h.Deps.Logger.PrintError(liveErr, map[string]string{
				"error":   liveErr.Error(),
				"message": "Error retrieving live status for users",
			})
			// Don't fail the request, just continue without live status
		}
	}

	// Convert to response with live status
	nearbyUserResponses := make([]NearbyUserResponse, len(users))
	for i, user := range users {
		streamID, isLive := liveUsers[user.ID]
		nearbyUserResponses[i] = ToNearbyUserResponse(user, isLive, streamID)
	}

	return responses.SendPaginatedResponse(c, fiber.StatusOK, nearbyUserResponses, paginationParams.Page, paginationParams.Limit, paginationParams.MaxPages, "Nearby users fetched successfully")
}

// @Accept json
// @Summary Get Other User's Profile Details
// @Description Retrieves the profile details of another user by their ID
// @Tags users
// @Produce json
// @Param id path string true "ID of the user to retrieve"
// @Security BearerAuth
// @Router /users/{id} [get]
func (h *Handler) GetOtherUserProfileHandler(c *fiber.Ctx) error {
	accessTokenPayload := c.Locals(middleware.AuthorizationPayloadKey).(*tokenizer.Payload)
	viewerID := accessTokenPayload.Sub

	userId := c.Params("id")

	v := validator.New()
	validateUserIDParam(v, c)
	if !v.Valid() {
		return responses.ValidationFailed(c, v.Errors)
	}

	goCtx, cancel := context.WithTimeout(context.Background(), constants.DefaultContextTimeout)
	defer cancel()

	// Use viewer-specific cache key so IsFollowing is correct per viewer
	cacheKey := redisx.UserProfileViewerKey(userId, viewerID)

	// Try to get from cache first
	if h.Deps.RedisClient != nil {
		cachedData, err := h.Deps.RedisClient.Client.Get(goCtx, cacheKey).Result()
		if err == nil {
			var cachedUser db.GetAnotherUserProfileRow
			if json.Unmarshal([]byte(cachedData), &cachedUser) == nil {
				return responses.OKResponse(c, cachedUser)
			}
		}
	}

	// Cache miss - fetch from DB
	user, err := h.Deps.Store.GetAnotherUserProfile(goCtx, db.GetAnotherUserProfileParams{
		ID:         userId,
		FollowerID: viewerID,
	})
	if err != nil {
		if errors.Is(err, db.ErrRecordNotFound) {
			return responses.NotFound(c, "User not found")
		}
		return responses.ServerError(c, err)
	}

	// Cache the result with 1 day TTL
	if h.Deps.RedisClient != nil {
		if jsonData, err := json.Marshal(user); err == nil {
			if err := h.Deps.RedisClient.Client.Set(goCtx, cacheKey, jsonData, redisx.OneDayCacheTTL).Err(); err != nil {
				h.Deps.Logger.PrintError(err, map[string]string{
					"action":  "cache_user_profile",
					"user_id": userId,
				})
			}
		}
	}

	return responses.OKResponse(c, user)
}
