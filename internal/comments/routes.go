package comments

import "github.com/gofiber/fiber/v3"

func (h *CommentHandler) RegisterRoutes(router fiber.Router) {
	commentRouter := router.Group("/comments")
	commentRouter.Post("", h.CreateCommentHandler)
	commentRouter.Get("/:postId", h.GetCommentsHandler)
	commentRouter.Post("/:commentId/like", h.LikeCommentHandler)
	commentRouter.Delete("/:commentId/unlike", h.UnlikeCommentHandler)

}
