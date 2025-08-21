package chats

import (
	"github.com/gofiber/fiber/v2"
)

func (h *Handler) RegisterRoutes(router fiber.Router) {
	chatAPI := router.Group("/chat")
	chatAPI.Post("/chats/personal", h.GetOrCreatePersonalChatHandler)
	chatAPI.Get("/chats", h.GetActiveChatLastMessagesHandler)
	chatAPI.Get("/messages/:chatId", h.GetMessagesInChatHandler)
	chatAPI.Post("/messages/:chatId/read", h.MarkMessageAsReadHandler)

}
