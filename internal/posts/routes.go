package posts

import "github.com/gofiber/fiber/v3"

func (h *PostHandler) RegisterRoutes(router fiber.Router) {
	postRouter := router.Group("/posts")
	postRouter.Post("", h.CreatePostHandler)
	postRouter.Get("", h.GetAllPostsHandler)
	// Static route before the /:postId param route so "map" isn't read as an id.
	postRouter.Get("/map", h.GetPostsForMapHandler)
	postRouter.Get("/:postId", h.GetPostByIdHandler)
	postRouter.Post("/:postId/like", h.LikePostHandler)
	postRouter.Delete("/:postId/like", h.UnlikePostHandler)
	postRouter.Post("/:postId/view", h.ViewPostHandler)
	postRouter.Patch("/:postID", h.UpdatePostHandler)
	postRouter.Delete("/:postID", h.DeletePostHandler)

	// Get post metrics
	postRouter.Get("/:postId/metrics", h.GetPostMetricsHandler)
}
