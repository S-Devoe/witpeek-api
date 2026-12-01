package livestream

import (
	"github.com/gofiber/fiber/v3"
	"github.com/witpeek/internal/middleware"
)

func (h *Handler) RegisterRoutes(router fiber.Router) {
	livestreamRouter := router.Group("/livestreams")

	// Apply authentication middleware to all routes
	livestreamRouter.Use(middleware.AuthMiddleware(h.Deps.TokenMaker))

	// Discovery routes that must come BEFORE /:streamId to avoid param conflict
	livestreamRouter.Get("/live-users", h.GetLiveUsersHandler)
	// The host's own ongoing stream, to rejoin after leaving/crashing.
	livestreamRouter.Get("/me/active", h.GetMyActiveLiveStreamHandler)

	// Stream lifecycle
	livestreamRouter.Post("/", h.CreateLiveStreamHandler)
	livestreamRouter.Post("/:streamId/end", h.EndLiveStreamHandler)

	// Viewer interactions
	livestreamRouter.Post("/:streamId/join", h.JoinLiveStreamHandler)
	livestreamRouter.Post("/:streamId/leave", h.LeaveLiveStreamHandler)

}

func (h *Handler) RegisterUnguaredRoutes(router fiber.Router) {

	webhookRouter := router.Group("/livestreams/webhooks")
	webhookRouter.Post("/stream-started", h.HandleStreamStartedWebhook)
	webhookRouter.Post("/stream-ended", h.HandleStreamEndedWebhook)
	webhookRouter.Post("/viewer-joined", h.HandleViewerJoinedWebhook)
	webhookRouter.Post("/viewer-left", h.HandleViewerLeftWebhook)
}
