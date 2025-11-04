package livestream

import (
	"github.com/gofiber/fiber/v2"
	"github.com/witpeek/helpers/responses"
)

// TODO: Implement these handlers

func (h *Handler) GetLiveStreamHandler(ctx *fiber.Ctx) error {
	return responses.NotFound(ctx, "endpoint not yet implemented")
}

func (h *Handler) UpdateLiveStreamHandler(ctx *fiber.Ctx) error {
	return responses.NotFound(ctx, "endpoint not yet implemented")
}

func (h *Handler) UpdateStreamStatusHandler(ctx *fiber.Ctx) error {
	return responses.NotFound(ctx, "endpoint not yet implemented")
}

func (h *Handler) DeleteLiveStreamHandler(ctx *fiber.Ctx) error {
	return responses.NotFound(ctx, "endpoint not yet implemented")
}

func (h *Handler) GetLiveStreamsByStatusHandler(ctx *fiber.Ctx) error {
	return responses.NotFound(ctx, "endpoint not yet implemented")
}

func (h *Handler) GetLiveStreamsByLocationHandler(ctx *fiber.Ctx) error {
	return responses.NotFound(ctx, "endpoint not yet implemented")
}

func (h *Handler) GetNearbyLiveStreamsHandler(ctx *fiber.Ctx) error {
	return responses.NotFound(ctx, "endpoint not yet implemented")
}

func (h *Handler) GetMyLiveStreamHistoryHandler(ctx *fiber.Ctx) error {
	return responses.NotFound(ctx, "endpoint not yet implemented")
}

func (h *Handler) JoinLiveStreamHandler(ctx *fiber.Ctx) error {
	return responses.NotFound(ctx, "endpoint not yet implemented")
}

func (h *Handler) LeaveLiveStreamHandler(ctx *fiber.Ctx) error {
	return responses.NotFound(ctx, "endpoint not yet implemented")
}

func (h *Handler) GetStreamViewersHandler(ctx *fiber.Ctx) error {
	return responses.NotFound(ctx, "endpoint not yet implemented")
}

func (h *Handler) AddCommentHandler(ctx *fiber.Ctx) error {
	return responses.NotFound(ctx, "endpoint not yet implemented")
}

func (h *Handler) GetCommentsHandler(ctx *fiber.Ctx) error {
	return responses.NotFound(ctx, "endpoint not yet implemented")
}

func (h *Handler) DeleteCommentHandler(ctx *fiber.Ctx) error {
	return responses.NotFound(ctx, "endpoint not yet implemented")
}

func (h *Handler) PinCommentHandler(ctx *fiber.Ctx) error {
	return responses.NotFound(ctx, "endpoint not yet implemented")
}

func (h *Handler) LikeStreamHandler(ctx *fiber.Ctx) error {
	return responses.NotFound(ctx, "endpoint not yet implemented")
}

func (h *Handler) UnlikeStreamHandler(ctx *fiber.Ctx) error {
	return responses.NotFound(ctx, "endpoint not yet implemented")
}

func (h *Handler) HasLikedStreamHandler(ctx *fiber.Ctx) error {
	return responses.NotFound(ctx, "endpoint not yet implemented")
}

func (h *Handler) GetStreamStatsHandler(ctx *fiber.Ctx) error {
	return responses.NotFound(ctx, "endpoint not yet implemented")
}

// Webhook handlers for ZegoCloud callbacks

func (h *Handler) HandleStreamStartedWebhook(ctx *fiber.Ctx) error {
	return responses.NotFound(ctx, "endpoint not yet implemented")
}

func (h *Handler) HandleStreamEndedWebhook(ctx *fiber.Ctx) error {
	return responses.NotFound(ctx, "endpoint not yet implemented")
}

func (h *Handler) HandleViewerJoinedWebhook(ctx *fiber.Ctx) error {
	return responses.NotFound(ctx, "endpoint not yet implemented")
}

func (h *Handler) HandleViewerLeftWebhook(ctx *fiber.Ctx) error {
	return responses.NotFound(ctx, "endpoint not yet implemented")
}
