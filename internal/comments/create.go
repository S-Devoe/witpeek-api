package comments

import (
	"fmt"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/witpeek/helpers"
	"github.com/witpeek/helpers/responses"
	"github.com/witpeek/helpers/validations"
	"github.com/witpeek/helpers/validator"
	redisx "github.com/witpeek/infra/redis"
	tokenizer "github.com/witpeek/internal/auth_token"
	"github.com/witpeek/internal/middleware"
)

// @Accept json
// @Summary Create a new comment for a post
// @Description Allows the logged-in user to create a new comment
// @Tags comments
// @Produce json
// @Param body body CreateCommentRequest true "Comment creation request"
// @Security BearerAuth
// @Router /comments [post]
func (h *CommentHandler) CreateCommentHandler(ctx *fiber.Ctx) error {
	accessTokenPayload := ctx.Locals(middleware.AuthorizationPayloadKey).(*tokenizer.Payload)
	userID := accessTokenPayload.Sub
	var req CreateCommentRequest

	if err := validations.ReadJSON(ctx, &req); err != nil {
		return responses.BadRequest(ctx, err)
	}
	commentID, err := helpers.GenerateULID()
	if err != nil {
		return responses.ServerError(ctx, err)
	}

	v := validator.New()
	validateCreateCommentRequest(v, &req)
	if !v.Valid() {
		return responses.ValidationFailed(ctx, v.Errors)
	}

	timestamp := time.Now().Unix()

	commentHashKey := redisx.CommentKey(commentID.String())

	createPostCommentKey := redisx.CreatePostCommentKey(req.PostID, commentID.String())
	metricsKey := redisx.CommentsMetricKey(commentID.String())
	streamKey := redisx.StreamNameComments

	result, err := redisx.CommentPostScript.Run(ctx.Context(), h.Deps.RedisClient.Client,
		[]string{
			commentHashKey,
			createPostCommentKey,
			metricsKey,
			streamKey,
		}, commentID.String(), userID, req.PostID, req.Content, timestamp).Result()

	if err != nil {
		h.Deps.Logger.PrintError(err, map[string]string{
			"action":     "create_comment_redis",
			"post_id":    req.PostID,
			"comment_id": commentID.String(),
			"user_id":    userID,
		})
		return responses.ServerError(ctx, err)
	}

	success := result.(int64) == 1
	if !success {
		return responses.ServerError(ctx, fmt.Errorf("failed to create comment"))
	}

	// arg := db.CreateCommentParams{
	// 	ID:       commentID.String(),
	// 	AuthorID: accessTokenPayload.Sub,
	// 	Content:  req.Content,
	// }

	// if mediaJSON, err := MarshalMediaData(req.MediaData); err == nil {
	// 	arg.MediaData = mediaJSON
	// }

	// goCtx, cancel := context.WithTimeout(context.Background(), constants.DefaultContextTimeout)
	// defer cancel()

	// post, err := h.Deps.Store.CreatePost(goCtx, arg)
	// if err != nil {
	// 	return responses.ServerError(ctx, err)
	// }
	// mediaData, err := UnmarshalMediaData(post.MediaData)
	// if err != nil {
	// 	h.Deps.Logger.PrintError(err, map[string]string{
	// 		"error":   err.Error(),
	// 		"message": "error unmarshalling media data",
	// 	})
	// }

	// return responses.CreatedResponse(ctx, &CreatePostResponse{
	// 	ID:           post.ID,
	// 	AuthorID:     post.AuthorID,
	// 	Content:      helpers.PGTextToStringOrNil(post.Content),
	// 	PostType:     post.PostType,
	// 	LocationCode: post.LocationCode,
	// 	MediaData:    mediaData,
	// 	CreatedAt:    post.CreatedAt,
	// }, "Post created successfully")

	return responses.OKResponse(ctx, fiber.Map{
		"commentId": commentID.String(),
		"message":   "Comment created successfully",
	})
}
