package livestream

import (
	"github.com/gofiber/fiber/v2"
	"github.com/witpeek/internal/middleware"
)

func (h *Handler) RegisterRoutes(router fiber.Router) {
	livestreamRouter := router.Group("/livestreams")

	// Apply authentication middleware to all routes
	livestreamRouter.Use(middleware.AuthMiddleware(h.Deps.TokenMaker))

	// Discovery routes that must come BEFORE /:streamId to avoid param conflict
	livestreamRouter.Get("/live-users", h.GetLiveUsersHandler)
	livestreamRouter.Get("/status/:status", h.GetLiveStreamsByStatusHandler)
	livestreamRouter.Get("/location/:locationCode", h.GetLiveStreamsByLocationHandler)
	livestreamRouter.Get("/nearby", h.GetNearbyLiveStreamsHandler)
	livestreamRouter.Get("/history/me", h.GetMyLiveStreamHistoryHandler)

	// Stream lifecycle
	livestreamRouter.Post("/", h.CreateLiveStreamHandler)
	livestreamRouter.Get("/:streamId", h.GetLiveStreamHandler)
	livestreamRouter.Patch("/:streamId", h.UpdateLiveStreamHandler)
	livestreamRouter.Patch("/:streamId/status", h.UpdateStreamStatusHandler)
	livestreamRouter.Delete("/:streamId", h.DeleteLiveStreamHandler)
	livestreamRouter.Post("/:streamId/end", h.EndLiveStreamHandler)

	// Viewer interactions
	livestreamRouter.Post("/:streamId/join", h.JoinLiveStreamHandler)
	livestreamRouter.Post("/:streamId/leave", h.LeaveLiveStreamHandler)
	livestreamRouter.Get("/:streamId/viewers", h.GetStreamViewersHandler)

	// Comments
	livestreamRouter.Post("/:streamId/comments", h.AddCommentHandler)
	livestreamRouter.Get("/:streamId/comments", h.GetCommentsHandler)
	livestreamRouter.Delete("/comments/:commentId", h.DeleteCommentHandler)
	livestreamRouter.Patch("/comments/:commentId/pin", h.PinCommentHandler)

	// Likes
	livestreamRouter.Post("/:streamId/like", h.LikeStreamHandler)
	livestreamRouter.Delete("/:streamId/like", h.UnlikeStreamHandler)
	livestreamRouter.Get("/:streamId/liked", h.HasLikedStreamHandler)

	// Stats
	livestreamRouter.Get("/:streamId/stats", h.GetStreamStatsHandler)

}

func (h *Handler) RegisterUnguaredRoutes(router fiber.Router) {

	webhookRouter := router.Group("/livestreams/webhooks")
	webhookRouter.Post("/stream-started", h.HandleStreamStartedWebhook)
	webhookRouter.Post("/stream-ended", h.HandleStreamEndedWebhook)
	webhookRouter.Post("/viewer-joined", h.HandleViewerJoinedWebhook)
	webhookRouter.Post("/viewer-left", h.HandleViewerLeftWebhook)
}
