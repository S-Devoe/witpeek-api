package posts

import "github.com/gofiber/fiber/v2"

func (h *PostHandler) RegisterRoutes(router fiber.Router) {
	postRouter := router.Group("/posts")
	postRouter.Post("", h.CreatePostHandler)
	postRouter.Get("", h.GetAllPostsHandler)
	postRouter.Get(":postId", h.GetPostByIdHandler)

}
