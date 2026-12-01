package chats

import (
	"context"
	"fmt"
	"strconv"

	"github.com/gofiber/fiber/v3"
	"github.com/oklog/ulid/v2"
	"github.com/witpeek/helpers"
	"github.com/witpeek/helpers/constants"
	"github.com/witpeek/helpers/responses"
	"github.com/witpeek/helpers/validator"
	tokenizer "github.com/witpeek/internal/auth_token"
	db "github.com/witpeek/internal/db/sqlc"
	"github.com/witpeek/internal/middleware"
	ws "github.com/witpeek/internal/websocket"
)

// CreatePersonalChatRequest represents the request body for creating a personal chat
type CreatePersonalChatRequest struct {
	ToUserID string `json:"toUserId" example:"01ARZ3NDEKTSV4RRFFQ69G5FAV" validate:"required"`
}

type CreatePersonalChatResponse struct {
	ChatID string `json:"chatId" example:"01ARZ3NDEKTSV4RRFFQ69G5FAV"`
}

// @Summary Create or find a personal chat with another user
// @Description Creates a personal chat with another user if it doesn't exist, or returns the existing chat ID.
// @Tags chats
// @Accept json
// @Produce json
// @Success 200 {object} CreatePersonalChatResponse "Chat created or found successfully"
// @Param body body CreatePersonalChatRequest true "Request body containing the ID of the user to chat with"
// @Security BearerAuth
// @Router /chat/chats/personal [post]
func (h *Handler) GetOrCreatePersonalChatHandler(c fiber.Ctx) error {
	accessTokenPayload := c.Locals(middleware.AuthorizationPayloadKey).(*tokenizer.Payload)

	var req CreatePersonalChatRequest
	if err := c.Bind().Body(&req); err != nil {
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

	return responses.OKResponse(c, CreatePersonalChatResponse{ChatID: chatID}, "Chat created or found successfully")
}

// @Summary Get active chats with last messages
// @Description Retrieves all active chats for the user with their last messages and unread counts
// @Tags chats
// @Accept json
// @Produce json
// @Success 200 {array} ChatInfo "List of active chats with last messages"
// @Security BearerAuth
// @Router /chat/chats [get]
func (h *Handler) GetActiveChatLastMessagesHandler(c fiber.Ctx) error {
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
		var unreadDisplay string
		var hasUnread bool
		if chat.UnreadCount >= 9 {
			unreadDisplay = "9+"
			hasUnread = true
		} else if chat.UnreadCount > 0 {
			unreadDisplay = strconv.Itoa(int(chat.UnreadCount))
			hasUnread = true
		} else {
			unreadDisplay = "0"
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

			var senderImageUrl *string
			if chat.LastMessageSenderImageUrl.Valid && chat.LastMessageSenderImageUrl.String != "" {
				senderImageUrl = &chat.LastMessageSenderImageUrl.String
			}

			var messageType db.MType
			if chat.LastMessageType.Valid {
				messageType = chat.LastMessageType.MType
			} else {
				messageType = "text"
			}

			chatInfo.LastMessage = LastMessage{
				ID:          chat.LastMessageID.String,
				Content:     helpers.PGTextToString(chat.LastMessageContent),
				SenderID:    helpers.PGTextToString(chat.LastMessageSenderID),
				SenderName:  helpers.PGTextToString(chat.LastMessageSenderName),
				ImageUrl:    senderImageUrl,
				MessageType: messageType,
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

type GetMessagesInChatResponse struct {
	Messages   []ChatMessagesResponse `json:"messages"`
	HasMore    bool                   `json:"hasMore"`
	NextCursor string                 `json:"nextCursor,omitempty"`
}

// @Summary Get paginated messages in a chat
// @Description Retrieves messages in a chat with pagination support using cursor-based pagination
// @Tags chats
// @Accept json
// @Produce json
// @Param chatId path string true "Chat ID"
// @Param cursor query string false "Cursor for pagination (ULID of last message)"
// @Success 200 {object} GetMessagesInChatResponse "Messages retrieved successfully"
// @Security BearerAuth
// @Router /chat/messages/{chatId} [get]
func (h *Handler) GetMessagesInChatHandler(c fiber.Ctx) error {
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

	// Only active participants may read a chat. Respond 404 so chat IDs can't
	// be probed.
	inChat, err := h.Deps.Store.IsUserInChat(goCtx, db.IsUserInChatParams{
		ChatID: chatID,
		UserID: accessTokenPayload.Sub,
	})
	if err != nil {
		return responses.ServerError(c, err)
	}
	if !inChat {
		return responses.NotFound(c, "chat not found")
	}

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

	return responses.OKResponse(c, GetMessagesInChatResponse{
		Messages:   transformChatMessages(messages),
		HasMore:    hasMore,
		NextCursor: nextCursor,
	}, "Messages retrieved successfully")

}
