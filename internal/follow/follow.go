package follow

import (
	"context"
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

type FollowUserResponse struct {
	Message string `json:"message"`
}

// @Accept json
// @Summary Follow a user
// @Description Allows the logged-in user to follow another user by their ID
// @Tags follow
// @Produce json
// @Param id path string true "ID of the user to follow"
// @Success 200 {object} FollowUserResponse "User followed successfully"
// @Security BearerAuth
// @Router /follow/{id} [post]
func (h *Handler) FollowUserHandler(c fiber.Ctx) error {
	accessTokenPayload := c.Locals(middleware.AuthorizationPayloadKey).(*tokenizer.Payload)
	followerID := accessTokenPayload.Sub
	// Logic to follow a user
	followedID := c.Params("id")

	v := validator.New()
	validateFollowUserIDParam(v, c)
	if !v.Valid() {
		return responses.ValidationFailed(c, v.Errors)
	}

	goCtx, cancel := context.WithTimeout(c.Context(), constants.DefaultContextTimeout)
	defer cancel()

	_, uErr := users.GetUserByIDCached(h.Deps, followedID)
	if uErr != nil {
		if strings.HasPrefix(uErr.Error(), users.UserNotFoundConst) {
			return responses.NotFound(c, "User not found")
		}
		return responses.ServerError(c, uErr)
	}

	id, _ := helpers.GenerateULID()

	arg := db.FollowUserParams{
		FollowerID: followerID,
		FollowedID: followedID,
		ID:         id.String(),
	}
	inserted, err := h.Deps.Store.FollowUser(goCtx, arg)
	if err != nil {

		if db.ErrorCode(err) == db.CheckViolation {
			return responses.BadRequest(c, fmt.Errorf("You cannot follow yourself or a user you are already following."))

		}
		return responses.ServerError(c, err)
	}

	// Invalidate the viewer's cached view of the followed user's profile
	if h.Deps.RedisClient != nil {
		cacheKey := redisx.UserProfileViewerKey(followedID, followerID)
		if err := h.Deps.RedisClient.Client.Del(goCtx, cacheKey).Err(); err != nil {
			h.Deps.Logger.PrintError(err, map[string]string{
				"action":      "invalidate_profile_cache_on_follow",
				"followed_id": followedID,
				"follower_id": followerID,
			})
		}
	}

	// Already following: nothing changed, so don't notify again.
	if inserted == 0 {
		return responses.OKResponse(c, &FollowUserResponse{
			Message: "User followed successfully",
		})
	}

	// Send push notification to the followed user
	go func() {
		followerName := "Someone"

		bgCtx, bgCancel := context.WithTimeout(context.Background(), constants.DefaultContextTimeout)
		defer bgCancel()

		followerUser, fErr := users.GetUserByIDCached(h.Deps, followerID)
		if fErr == nil && followerUser.Name != nil && *followerUser.Name != "" {
			followerName = *followerUser.Name
		}

		if enqErr := h.NotificationEnqueuer.EnqueueFollowNotification(bgCtx, followedID, followerName, followerID); enqErr != nil {
			h.Deps.Logger.PrintError(enqErr, map[string]string{
				"action":      "enqueue_follow_notification",
				"followed_id": followedID,
				"follower_id": followerID,
			})
		}
	}()

	return responses.OKResponse(c, &FollowUserResponse{
		Message: "User followed successfully",
	})
}

// @Accept json
// @Summary Unfollow a user
// @Description Allows the logged-in user to unfollow another user by their ID
// @Tags follow
// @Produce json
// @Param id path string true "ID of the user to unfollow"
// @Success 200 {object} FollowUserResponse "User unfollowed successfully"
// @Security BearerAuth
// @Router /follow/remove/{id} [delete]
func (h *Handler) UnfollowUserHandler(c fiber.Ctx) error {
	accessTokenPayload := c.Locals(middleware.AuthorizationPayloadKey).(*tokenizer.Payload)
	followedID := c.Params("id")

	v := validator.New()
	validateFollowUserIDParam(v, c)
	if !v.Valid() {
		return responses.ValidationFailed(c, v.Errors)
	}

	goCtx, cancel := context.WithTimeout(c.Context(), constants.DefaultContextTimeout)
	defer cancel()

	_, uErr := users.GetUserByIDCached(h.Deps, followedID)
	if uErr != nil {
		if strings.HasPrefix(uErr.Error(), users.UserNotFoundConst) {
			return responses.NotFound(c, "User not found")
		}
		return responses.ServerError(c, uErr)
	}

	arg := db.UnfollowUserParams{
		FollowerID: accessTokenPayload.Sub,
		FollowedID: followedID,
	}
	err := h.Deps.Store.UnfollowUser(goCtx, arg)
	if err != nil {
		return responses.ServerError(c, err)
	}

	// Invalidate the viewer's cached view of the unfollowed user's profile
	if h.Deps.RedisClient != nil {
		cacheKey := redisx.UserProfileViewerKey(followedID, accessTokenPayload.Sub)
		if err := h.Deps.RedisClient.Client.Del(goCtx, cacheKey).Err(); err != nil {
			h.Deps.Logger.PrintError(err, map[string]string{
				"action":      "invalidate_profile_cache_on_unfollow",
				"followed_id": followedID,
				"follower_id": accessTokenPayload.Sub,
			})
		}
	}

	return responses.DeletedSuccessResponse(c, &FollowUserResponse{
		Message: "User unfollowed successfully",
	})
}
