package posts

import "github.com/gofiber/fiber/v2"

func (h *PostHandler) RegisterRoutes(router fiber.Router) {
	postRouter := router.Group("/posts")
	postRouter.Post("", h.CreatePostHandler)
	postRouter.Get("", h.GetAllPostsHandler)
	postRouter.Get(":postId", h.GetPostByIdHandler)

	// Like/Unlike endpoints
	postRouter.Post(":postId/like", h.LikePostHandler)
	postRouter.Delete(":postId/like", h.UnlikePostHandler)

	// View tracking endpoint
	postRouter.Post(":postId/view", h.ViewPostHandler)

	// Get post metrics
	postRouter.Get(":postId/metrics", h.GetPostMetricsHandler)
}
