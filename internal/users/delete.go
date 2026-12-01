package users

import (
	"context"
	"errors"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/witpeek/helpers/constants"
	"github.com/witpeek/helpers/responses"
	redisx "github.com/witpeek/infra/redis"
	tokenizer "github.com/witpeek/internal/auth_token"
	db "github.com/witpeek/internal/db/sqlc"
	"github.com/witpeek/internal/livestream"
	"github.com/witpeek/internal/middleware"
	"github.com/witpeek/internal/posts"
	"github.com/witpeek/internal/tokens"
)

type DeleteAccountResponse struct {
	Message string `json:"message" example:"Your account has been deleted"`
}

// @Summary Delete my account
// @Description Deletes the logged-in user's account. The account is soft-deleted at once: the user is signed out
// @Description everywhere, their posts, comments and running alert are removed from the app, follow and trusted-contact
// @Description links are removed, and the same email, phone number and username can be used to register again.
// @Description The remaining data is permanently deleted after 2 years.
// @Tags users
// @Produce json
// @Success 200 {object} responses.Envelope{data=users.DeleteAccountResponse} "Account deleted"
// @Failure 401 {object} responses.ErrorResponse "Missing/invalid token, or the account was already deleted"
// @Failure 404 {object} responses.ErrorResponse "Account not found or already deleted"
// @Security BearerAuth
// @Router /users/me [delete]
func (h *Handler) DeleteAccountHandler(c fiber.Ctx) error {
	payload, ok := c.Locals(middleware.AuthorizationPayloadKey).(*tokenizer.Payload)
	if !ok || payload == nil {
		return responses.AuthRequired(c)
	}
	userID := payload.Sub

	goCtx, cancel := context.WithTimeout(c.Context(), constants.DefaultContextTimeout)
	defer cancel()

	result, err := h.Deps.Store.SoftDeleteUserTx(goCtx, userID)
	if err != nil {
		if errors.Is(err, db.ErrRecordNotFound) {
			return responses.NotFound(c, "account not found or already deleted")
		}
		h.Deps.Logger.PrintError(err, map[string]string{
			"user_id": userID,
			"action":  "soft_delete_account",
		})
		return responses.ServerError(c, err)
	}

	h.cleanUpDeletedAccount(goCtx, userID, result)

	h.Deps.Logger.PrintInfo("Account soft-deleted", map[string]string{"user_id": userID})
	return responses.OKResponse(c, DeleteAccountResponse{
		Message: "Your account has been deleted",
	})
}

// cleanUpDeletedAccount signs the user out and drops cached data after the
// database transaction has committed. Each step is best-effort: the account
// is already deleted, so failures are logged rather than returned.
func (h *Handler) cleanUpDeletedAccount(ctx context.Context, userID string, result db.SoftDeleteUserResult) {
	if h.Deps.RedisClient == nil {
		return
	}
	rc := h.Deps.RedisClient.Client
	logErr := func(action string, err error) {
		if err != nil {
			h.Deps.Logger.PrintError(err, map[string]string{"user_id": userID, "action": action})
		}
	}

	// Reject access tokens issued before the deletion for as long as they could
	// still be valid, and revoke every refresh token.
	ttl := h.Deps.Config.AccessTokenTTL + time.Hour
	logErr("mark_user_deleted", rc.Set(ctx, redisx.DeletedUserKey(userID), "1", ttl).Err())
	logErr("revoke_refresh_tokens", tokens.RevokeAllRefreshTokensForUser(h.Deps.RedisClient, userID))

	// Profile and settings caches.
	logErr("delete_profile_cache", rc.Del(ctx, redisx.UserProfileKey(userID), redisx.AlertSettingsKey(userID)).Err())
	redisx.InvalidatePatternKeys(ctx, rc, redisx.UserProfileViewerPattern(userID))

	// The user's posts are hidden now; drop caches that could still show them.
	invalidator := posts.NewPostCacheInvalidator(rc)
	logErr("invalidate_author_posts", invalidator.InvalidateAuthorPosts(ctx, userID))
	for _, postID := range result.DeletedPostIDs {
		logErr("invalidate_single_post", invalidator.InvalidateSinglePost(ctx, postID))
	}
	logErr("invalidate_map_posts", rc.Del(ctx, posts.MapPostsCacheKey).Err())

	// Any running alert was ended.
	logErr("remove_live_status", livestream.RemoveUserLiveStatus(ctx, rc, userID))
	if len(result.EndedStreamIDs) > 0 {
		logErr("invalidate_live_users", rc.Del(ctx, redisx.LiveUsersCacheKey).Err())
	}
}
