package comments

import (
	"context"

	"github.com/gofiber/fiber/v2"
	"github.com/witpeek/helpers"
	"github.com/witpeek/helpers/constants"
	"github.com/witpeek/helpers/responses"
	"github.com/witpeek/helpers/validator"
	tokenizer "github.com/witpeek/internal/auth_token"
	db "github.com/witpeek/internal/db/sqlc"
	"github.com/witpeek/internal/middleware"
)

type GetPostCommentsResponse struct {
	Results    []GetCommentsResponse `json:"results"`
	HasMore    bool                  `json:"hasMore"`
	NextCursor string                `json:"nextCursor,omitempty"`
}

// @Summary Get comments for a post
// @Description Retrieves comments for a specific post with pagination support
// @Tags comments
// @Accept json
// @Produce json
// @Param postId path string true "Post ID"
// @Param cursor query string false "Cursor for pagination (ULID of last comment)"
// @Success 200 {object} GetPostCommentsResponse "Comments retrieved successfully"
// @Security BearerAuth
// @Router /comments/{postId} [get]
func (h *CommentHandler) GetCommentsHandler(ctx *fiber.Ctx) error {
	accessTokenPayload := ctx.Locals(middleware.AuthorizationPayloadKey).(*tokenizer.Payload)
	userID := accessTokenPayload.Sub

	postID := ctx.Params("postId", "")
	cursor := ctx.Query("cursor", "")

	v := validator.New()
	validateGetPostCommentsParams(v, postID, &cursor)
	if !v.Valid() {
		return responses.ValidationFailed(ctx, v.Errors)
	}

	goCtx, cancel := context.WithTimeout(context.Background(), constants.DefaultContextTimeout)
	defer cancel()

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

	comments, err := h.Deps.Store.GetCommentsByPostID(goCtx, db.GetCommentsByPostIDParams{
		PostID:        postID,
		CurrentUserID: userID,
		Limit:         constants.DefaultPageSize + 1,
		CursorID:      cursor,
	})
	if err != nil {
		h.Deps.Logger.PrintError(err, map[string]string{
			"error":   err.Error(),
			"message": "Error fetching comments",
		})
		return responses.ServerError(ctx, err)
	}

	var comment_responses []GetCommentsResponse = []GetCommentsResponse{}

	for _, comment := range comments {

		comment_responses = append(comment_responses, GetCommentsResponse{
			ID:                comment.ID,
			AuthorID:          comment.AuthorID,
			AuthorName:        helpers.PGTextToStringOrNil(comment.AuthorName),
			AuthorUsername:    helpers.PGTextToStringOrNil(comment.AuthorUsername),
			AuthorImageUrl:    helpers.PGTextToStringOrNil(comment.AuthorImageUrl),
			AuthorProfileType: comment.AuthorProfileType,
			Content:           &comment.Content,
			CreatedAt:         comment.CreatedAt,
			IsLiked:           comment.IsLiked,
			LikesCount:        comment.LikesCount,
		})
	}

	hasMore := false
	nextCursor := ""
	if int32(len(comments)) > int32(constants.DefaultPageSize) {
		hasMore = true
		comment_responses = comment_responses[:constants.DefaultPageSize]
	}
	if len(comments) > 0 && hasMore {
		nextCursor = comment_responses[len(comment_responses)-1].ID
	}

	return responses.OKResponse(ctx, GetPostCommentsResponse{
		Results:    comment_responses,
		HasMore:    hasMore,
		NextCursor: nextCursor,
	})
}
