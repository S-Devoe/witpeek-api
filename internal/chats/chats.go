package chats

import (
	"context"
	"fmt"

	"github.com/gofiber/fiber/v2"
	"github.com/oklog/ulid"
	"github.com/witpeek/helpers"
	"github.com/witpeek/helpers/constants"
	"github.com/witpeek/helpers/responses"
	"github.com/witpeek/helpers/validator"
	tokenizer "github.com/witpeek/internal/auth_token"
	db "github.com/witpeek/internal/db/sqlc"
	"github.com/witpeek/internal/middleware"
	ws "github.com/witpeek/internal/websocket"
)

type CreatePersonalChatRequest struct {
	ToUserID string `json:"toUserId"`
}

// @Summary: Create or find a personal chat with another user
// @Description: Creates a personal chat with another user if it doesn't exist, or returns the existing chat ID.
// @Tags: chats
// @Accept: json
// @Produce: json
// @Param: Authorization header string
// @Param: body body CreatePersonalChatRequest true "Request body containing the ID of the user to chat with"
// @Success: 200 {object} "Chat created or found successfully"
// @Security: BearerAuth
// @Router: /chat/chats/personal [post]
func (h *Handler) GetOrCreatePersonalChatHandler(c *fiber.Ctx) error {
	accessTokenPayload := c.Locals(middleware.AuthorizationPayloadKey).(*tokenizer.Payload)

	var req CreatePersonalChatRequest
	if err := c.BodyParser(&req); err != nil {
		return responses.BadRequest(c, fmt.Errorf("Invalid request body: %w", err))
	}

	fUserID := accessTokenPayload.Sub
	fromUserID, _ := ulid.Parse(fUserID)

	v := validator.New()
	validateCreatePersonalChatRequest(v, req)
	if !v.Valid() {
		return responses.BadRequest(c, fmt.Errorf("Invalid request: %s", v.Errors))
	}

	toUserID, err := ulid.Parse(req.ToUserID)
	if err != nil {
		return responses.BadRequest(c, fmt.Errorf("Invalid to user ID: %w", err))
	}

	// Check if chat already exists
	chatID, err := h.wsServer.FindOrCreatePersonalChat(fromUserID, toUserID)
	if err != nil {
		h.Deps.Logger.PrintError(fmt.Errorf("Failed to create/find chat"),
			map[string]string{
				"fromUserID": fromUserID.String(),
				"toUserID":   toUserID.String(),
				"error":      err.Error(),
			})
		return responses.ServerError(c, fmt.Errorf("Failed to create/find chat"))
	}

	return responses.OKResponse(c, fiber.Map{"chatId": chatID}, "Chat created or found successfully")
}

func (h *Handler) GetActiveChatLastMessagesHandler(c *fiber.Ctx) error {
	accessTokenPayload := c.Locals(middleware.AuthorizationPayloadKey).(*tokenizer.Payload)

	goCtx, cancel := context.WithTimeout(c.Context(), constants.DefaultContextTimeout)
	defer cancel()

	chats, err := h.Deps.Store.GetUserChatsWithLastMessage(goCtx, accessTokenPayload.Sub)
	if err != nil {
		h.Deps.Logger.PrintError(fmt.Errorf("Failed to get user chats"), map[string]string{
			"userId": accessTokenPayload.Sub,
			"error":  err.Error(),
		})
		return responses.ServerError(c, fmt.Errorf("Failed to get user chats"))
	}

	// Convert to response format
	var chatList []ChatInfo
	for _, chat := range chats {
		// Format unread count for display (show "9+" when count is 9 or more)
		var unreadDisplay interface{}
		var hasUnread bool
		if chat.UnreadCount >= 9 {
			unreadDisplay = "9+"
			hasUnread = true
		} else if chat.UnreadCount > 0 {
			unreadDisplay = chat.UnreadCount
			hasUnread = true
		} else {
			unreadDisplay = 0
			hasUnread = false
		}

		chatInfo := ChatInfo{
			ID:          chat.ChatID,
			ChatType:    chat.Type,
			Name:        helpers.PGTextToString(chat.Name),
			ImageUrl:    helpers.PGTextToString(chat.ImageUrl),
			CreatedAt:   chat.CreatedAt,
			UpdatedAt:   chat.UpdatedAt,
			UnreadCount: unreadDisplay,
			UnreadRaw:   chat.UnreadCount, // Keep raw number for logic
			HasUnread:   hasUnread,
		}

		// Add last message if it exists
		if chat.LastMessageID.Valid {
			chatInfo.LastMessage = LastMessage{
				ID:          chat.LastMessageID.String,
				Content:     helpers.PGTextToString(chat.LastMessageContent),
				SenderID:    helpers.PGTextToString(chat.LastMessageSenderID),
				SenderName:  helpers.PGTextToString(chat.LastMessageSenderName),
				MessageType: chat.LastMessageType,
				FileData:    chat.LastMessageFileData,
				CreatedAt:   *helpers.PGTimestamptzToTimeOrNil(chat.LastMessageAt),
			}
		}

		// Add other participant info for personal chats
		if chat.OtherUserID != nil {
			otherUserID, ok := chat.OtherUserID.(string)
			if ok && otherUserID != "" {
				participantInfo := Participant{
					UserID: otherUserID,
					Role:   "member",
				}

				// Add other user name if available
				if chat.OtherUserName != nil {
					if otherUserName, ok := chat.OtherUserName.(string); ok {
						participantInfo.Name = otherUserName
					}
				}

				// Add other user image if available
				if chat.OtherUserImageUrl != nil {
					if otherUserImageUrl, ok := chat.OtherUserImageUrl.(string); ok {
						participantInfo.ImageUrl = otherUserImageUrl
					}
				}

				chatInfo.Participants = []Participant{participantInfo}
			}

			chatList = append(chatList, chatInfo)
		}
	}
	return responses.OKResponse(c, chatList, "Active chats retrieved successfully")

}

// @Summary: Get paginated messages in a chat
// @Description: Retrieves messages in a chat with pagination support.
// @Tags: chats
// @Accept: json
// @Produce: json
// @Param: chatId path string true "Chat ID"
// @Param: cursor query string false "Cursor for pagination (ULID)"
// @Security: BearerAuth
// @Router: /messages/:chatId [get]
func (h *Handler) GetMessagesInChatHandler(c *fiber.Ctx) error {
	accessTokenPayload := c.Locals(middleware.AuthorizationPayloadKey).(*tokenizer.Payload)

	chatID := c.Params("chatId")
	cursor := c.Query("cursor", "")
	limit := ws.DefaultMessagePageSize

	v := validator.New()
	validateGetPaginatedMessagesParams(v, chatID, cursor)
	if !v.Valid() {
		return responses.ValidationFailed(c, v.Errors)
	}

	goCtx, cancel := context.WithTimeout(c.Context(), constants.DefaultContextTimeout)
	defer cancel()

	// Get messages using the same logic as WebSocket handler
	messages, err := h.Deps.Store.GetChatMessages(goCtx, db.GetChatMessagesParams{
		ChatID: chatID,
		Cursor: cursor,
		Limit:  int32(limit) + 1, // Request one extra to check for more
	})
	if err != nil {

		h.Deps.Logger.PrintError(fmt.Errorf("Failed to get messages in chat"),
			map[string]string{
				"chatId": chatID,
				"userId": accessTokenPayload.Sub,
				"error":  err.Error(),
			},
		)
		return responses.ServerError(c, fmt.Errorf("Failed to get messages"))

	}

	// Process pagination
	hasMore := false
	nextCursor := ""
	if int32(len(messages)) > int32(limit) {
		hasMore = true
		messages = messages[:limit]
	}
	if len(messages) > 0 && hasMore {
		nextCursor = messages[len(messages)-1].ID
	}

	return responses.OKResponse(c, fiber.Map{
		"messages":   messages,
		"hasMore":    hasMore,
		"nextCursor": nextCursor,
	})

}

// @Summary: Mark messages as read in a chat
// @Description: Marks all messages in a chat as read for the current user.
// @Tags: chats
// @Accept: json
// @Produce: json
// @Param: chatId path string true "Chat ID"
// @Security: BearerAuth
// @Router: /messages/:chatId/read [post]
func (h *Handler) MarkMessageAsReadHandler(c *fiber.Ctx) error {
	accessTokenPayload := c.Locals(middleware.AuthorizationPayloadKey).(*tokenizer.Payload)

	userID := accessTokenPayload.Sub
	uid, err := ulid.Parse(userID)
	if err != nil {
		return responses.BadRequest(c, fmt.Errorf("Invalid user ID: %w", err))
	}

	chatID := c.Params("chatId")
	if chatID == "" {
		return responses.BadRequest(c, fmt.Errorf("Chat ID is required"))
	}

	// Verify user is a participant in the chat
	isParticipant, err := h.Deps.Store.IsUserInChat(c.Context(), db.IsUserInChatParams{
		ChatID: chatID,
		UserID: userID,
	})
	if err != nil {
		return responses.ServerError(c, fmt.Errorf("Failed to verify chat access"))

	}

	if !isParticipant {
		return responses.ForbiddenRequest(c, "User is not a participant in this chat")
	}

	// Mark messages as read using the WebSocket server handler
	err = h.wsServer.HandleMarkMessagesAsRead(uid, chatID)
	if err != nil {
		return c.Status(500).JSON(fiber.Map{"error": "Failed to mark messages as read"})
	}

	return c.JSON(fiber.Map{"message": "Messages marked as read successfully"})

}
