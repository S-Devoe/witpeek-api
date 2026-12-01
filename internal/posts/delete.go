package posts

import (
	"context"
	"errors"
	"fmt"

	"github.com/gofiber/fiber/v3"
	"github.com/witpeek/helpers/constants"
	"github.com/witpeek/helpers/responses"
	"github.com/witpeek/helpers/validator"
	tokenizer "github.com/witpeek/internal/auth_token"
	db "github.com/witpeek/internal/db/sqlc"
	"github.com/witpeek/internal/middleware"
)

// @Accept json
// @Summary Delete a post
// @Description Allows the logged-in user to delete their own post
// @Tags posts
// @Produce json
// @Param postID path string true "ID of the post to delete"
// @Success 204 "Post deleted successfully"
// @Security BearerAuth
// @Router /posts/{postID} [delete]
func (h *PostHandler) DeletePostHandler(ctx fiber.Ctx) error {

	accessTokenPayload := ctx.Locals(middleware.AuthorizationPayloadKey).(*tokenizer.Payload)
	loggedInUserID := accessTokenPayload.Sub

	postID := ctx.Params("postID")

	v := validator.New()
	validatePostIdParam(v, postID)
	if !v.Valid() {
		return responses.ValidationFailed(ctx, v.Errors)
	}

	goCtx, cancel := context.WithTimeout(ctx.Context(), constants.DefaultContextTimeout)
	defer cancel()

	found_post, err := h.Deps.Store.GetPostByID(goCtx, db.GetPostByIDParams{
		ID: postID,
	})

	if err != nil {
		if errors.Is(err, db.ErrRecordNotFound) {
			return responses.NotFound(ctx, "Post not found")
		}
		h.Deps.Logger.PrintError(err, map[string]string{
			"error":   err.Error(),
			"message": fmt.Sprintf("Error retrieving post %s", postID),
		})
		return responses.ServerError(ctx, err)
	}

	if found_post.AuthorID != loggedInUserID {
		return responses.ForbiddenRequest(ctx, "you are not authorized to perform this action on this post")
	}

	deleted, err := h.Deps.Store.DeletePost(goCtx, postID)
	if err != nil {
		h.Deps.Logger.PrintError(err, map[string]string{
			"error":   err.Error(),
			"message": fmt.Sprintf("Error deleting post %s", postID),
		})
		return responses.ServerError(ctx, err)
	}

	// A concurrent delete of the same post already did the rest.
	if deleted == 0 {
		return responses.NotFound(ctx, "Post not found")
	}

	// Update author's post count via RabbitMQ
	h.enqueuePostCountUpdate(goCtx, found_post.AuthorID, "user_post_count_decrement")

	// Invalidate author's posts cache (post deleted)
	if err := h.InvalidateAuthorPostsCache(goCtx, found_post.AuthorID); err != nil {
		h.Deps.Logger.PrintError(err, map[string]string{
			"author_id": found_post.AuthorID,
			"action":    "invalidate_author_cache_on_delete",
		})
	}

	// Invalidate single post cache (post deleted)
	if err := h.InvalidateSinglePostCache(goCtx, postID); err != nil {
		h.Deps.Logger.PrintError(err, map[string]string{
			"post_id": postID,
			"action":  "invalidate_single_post_cache_on_delete",
		})
	}

	return responses.NoContent(ctx)

}
