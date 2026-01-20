package posts

import (
	"context"
	"errors"
	"fmt"

	"github.com/gofiber/fiber/v2"
	"github.com/witpeek/helpers"
	"github.com/witpeek/helpers/constants"
	"github.com/witpeek/helpers/responses"
	"github.com/witpeek/helpers/validations"
	"github.com/witpeek/helpers/validator"
	tokenizer "github.com/witpeek/internal/auth_token"
	db "github.com/witpeek/internal/db/sqlc"
	"github.com/witpeek/internal/middleware"
)

// @Accept json
// @Summary Update an existing post
// @Description Allows the logged-in user to update their existing post
// @Tags posts
// @Produce json
// @Param postID path string true "ID of the post to update"
// @Param body body UpdatePostRequest true "Post update request"
// @Success 200 {object} EditPostResponse "Post updated successfully"
// @Security BearerAuth
// @Router /posts/{postID} [patch]
func (h *PostHandler) UpdatePostHandler(ctx *fiber.Ctx) error {
	postID := ctx.Params("postID")

	accessTokenPayload := ctx.Locals(middleware.AuthorizationPayloadKey).(*tokenizer.Payload)
	loggedInUserID := accessTokenPayload.Sub

	var req UpdatePostRequest

	if err := validations.ReadJSON(ctx, &req); err != nil {
		return responses.BadRequest(ctx, err)
	}

	v := validator.New()
	validatePostIdParam(v, postID)
	validateUpdatePostRequest(v, &req)
	if !v.Valid() {
		return responses.ValidationFailed(ctx, v.Errors)
	}
	goCtx, cancel := context.WithTimeout(context.Background(), constants.DefaultContextTimeout)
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
		return responses.ForbiddenRequest(ctx, "you are not authorized to update this post")
	}

	exists, err := h.Deps.Store.PostExists(goCtx, postID)
	if err != nil {
		h.Deps.Logger.PrintError(err, map[string]string{
			"error":   err.Error(),
			"message": "Error checking post existence",
		})
		return responses.ServerError(ctx, err)
	}
	if !exists {
		return responses.NotFound(ctx, "Post not found")
	}

	arg := db.EditPostParams{
		ID:      postID,
		Content: helpers.StringOrNilToPGText(req.Content),
	}
	if mediaJSON, err := MarshalMediaData(req.MediaData); err == nil {
		arg.MediaData = mediaJSON
	}

	err = h.Deps.Store.EditPost(goCtx, arg)
	if err != nil {
		h.Deps.Logger.PrintError(err, map[string]string{
			"error":   err.Error(),
			"message": fmt.Sprintf("Error updating post %s", postID),
		})
		return responses.ServerError(ctx, err)
	}

	// Invalidate author's posts cache (post updated)
	if err := h.InvalidateAuthorPostsCache(goCtx, found_post.AuthorID); err != nil {
		h.Deps.Logger.PrintError(err, map[string]string{
			"author_id": found_post.AuthorID,
			"action":    "invalidate_author_cache_on_update",
		})
	}

	// Invalidate single post cache (post updated)
	if err := h.InvalidateSinglePostCache(goCtx, postID); err != nil {
		h.Deps.Logger.PrintError(err, map[string]string{
			"post_id": postID,
			"action":  "invalidate_single_post_cache_on_update",
		})
	}

	return responses.OKResponse(ctx, &EditPostResponse{
		Message: "Post updated successfully",
	})

}
