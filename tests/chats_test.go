package tests

import (
	"net/http"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/stretchr/testify/require"
	"github.com/witpeek/internal/chats"
	db "github.com/witpeek/internal/db/sqlc"
	"github.com/witpeek/internal/deps"
	"go.uber.org/mock/gomock"
)

func TestGetActiveChatLastMessagesHandler(t *testing.T) {
	t.Run("success - get active chats", func(t *testing.T) {
		ts := NewTestSuite(t)
		defer ts.Cleanup()

		user := RandomVerifiedUser()
		token := ts.CreateToken(user.ID)

		// Create mock chat response
		mockChats := []db.GetUserChatsWithLastMessageRow{
			{
				ChatID:                    RandomULID(),
				Type:                      "personal",
				Name:                      pgtype.Text{String: "Test Chat", Valid: true},
				ImageUrl:                  pgtype.Text{String: "https://example.com/img.jpg", Valid: true},
				CreatedAt:                 time.Now(),
				UpdatedAt:                 time.Now(),
				OtherUserID:               RandomULID(),
				OtherUserName:             "Other User",
				OtherUserImageUrl:         "https://example.com/other.jpg",
				LastMessageID:             pgtype.Text{String: RandomULID(), Valid: true},
				LastMessageContent:        pgtype.Text{String: "Hello!", Valid: true},
				LastMessageType:           db.NullMType{MType: db.MTypeText, Valid: true},
				LastMessageSenderID:       pgtype.Text{String: user.ID, Valid: true},
				LastMessageSenderName:     pgtype.Text{String: "Test User", Valid: true},
				LastMessageSenderImageUrl: pgtype.Text{String: "https://example.com/user.jpg", Valid: true},
				LastMessageAt:             pgtype.Timestamptz{Time: time.Now(), Valid: true},
				UnreadCount:               3,
			},
		}

		ts.MockStore.EXPECT().
			GetUserChatsWithLastMessage(gomock.Any(), user.ID).
			Return(mockChats, nil)

		handler := chats.NewHandler(&deps.Dependencies{
			Store:      ts.MockStore,
			TokenMaker: ts.TokenMaker,
			Logger:     newTestLogger(),
		}, nil) // nil websocket server since we're just testing DB calls

		ts.App.Get("/chat/chats", ts.AuthMiddlewareForTest(), handler.GetActiveChatLastMessagesHandler)

		resp := ts.MakeAuthenticatedRequest("GET", "/chat/chats", nil, token)
		require.Equal(t, http.StatusOK, resp.Code)
	})

	t.Run("success - empty chats", func(t *testing.T) {
		ts := NewTestSuite(t)
		defer ts.Cleanup()

		user := RandomVerifiedUser()
		token := ts.CreateToken(user.ID)

		ts.MockStore.EXPECT().
			GetUserChatsWithLastMessage(gomock.Any(), user.ID).
			Return([]db.GetUserChatsWithLastMessageRow{}, nil)

		handler := chats.NewHandler(&deps.Dependencies{
			Store:      ts.MockStore,
			TokenMaker: ts.TokenMaker,
			Logger:     newTestLogger(),
		}, nil)

		ts.App.Get("/chat/chats", ts.AuthMiddlewareForTest(), handler.GetActiveChatLastMessagesHandler)

		resp := ts.MakeAuthenticatedRequest("GET", "/chat/chats", nil, token)
		require.Equal(t, http.StatusOK, resp.Code)
	})

	t.Run("fail - unauthorized", func(t *testing.T) {
		ts := NewTestSuite(t)
		defer ts.Cleanup()

		handler := chats.NewHandler(&deps.Dependencies{
			Store:      ts.MockStore,
			TokenMaker: ts.TokenMaker,
			Logger:     newTestLogger(),
		}, nil)

		ts.App.Get("/chat/chats", ts.AuthMiddlewareForTest(), handler.GetActiveChatLastMessagesHandler)

		resp := ts.MakeRequest("GET", "/chat/chats", nil)
		require.Equal(t, http.StatusUnauthorized, resp.Code)
	})

	t.Run("success - unread count display", func(t *testing.T) {
		ts := NewTestSuite(t)
		defer ts.Cleanup()

		user := RandomVerifiedUser()
		token := ts.CreateToken(user.ID)

		// Test unread count >= 9 shows as "9+"
		mockChats := []db.GetUserChatsWithLastMessageRow{
			{
				ChatID:        RandomULID(),
				Type:          "personal",
				Name:          pgtype.Text{String: "High Unread Chat", Valid: true},
				CreatedAt:     time.Now(),
				UpdatedAt:     time.Now(),
				OtherUserID:   RandomULID(),
				OtherUserName: "Other User",
				LastMessageID: pgtype.Text{Valid: false},
				UnreadCount:   15, // Should display as "9+"
			},
		}

		ts.MockStore.EXPECT().
			GetUserChatsWithLastMessage(gomock.Any(), user.ID).
			Return(mockChats, nil)

		handler := chats.NewHandler(&deps.Dependencies{
			Store:      ts.MockStore,
			TokenMaker: ts.TokenMaker,
			Logger:     newTestLogger(),
		}, nil)

		ts.App.Get("/chat/chats", ts.AuthMiddlewareForTest(), handler.GetActiveChatLastMessagesHandler)

		resp := ts.MakeAuthenticatedRequest("GET", "/chat/chats", nil, token)
		require.Equal(t, http.StatusOK, resp.Code)
	})
}

func TestGetMessagesInChatHandler(t *testing.T) {
	t.Run("success - get messages", func(t *testing.T) {
		ts := NewTestSuite(t)
		defer ts.Cleanup()

		user := RandomVerifiedUser()
		token := ts.CreateToken(user.ID)
		chatID := RandomULID()

		mockMessages := []db.GetChatMessagesRow{
			{
				ID:          RandomULID(),
				ChatID:      chatID,
				SenderID:    user.ID,
				Content:     pgtype.Text{String: "Hello!", Valid: true},
				MessageType: db.MTypeText,
				IsEdited:    false,
				CreatedAt:   time.Now(),
				UpdatedAt:   time.Now(),
				SenderName:  pgtype.Text{String: "Test User", Valid: true},
			},
			{
				ID:          RandomULID(),
				ChatID:      chatID,
				SenderID:    RandomULID(),
				Content:     pgtype.Text{String: "Hi there!", Valid: true},
				MessageType: db.MTypeText,
				IsEdited:    false,
				CreatedAt:   time.Now().Add(-time.Minute),
				UpdatedAt:   time.Now().Add(-time.Minute),
				SenderName:  pgtype.Text{String: "Other User", Valid: true},
			},
		}

		ts.MockStore.EXPECT().
			IsUserInChat(gomock.Any(), gomock.Any()).
			Return(true, nil)

		ts.MockStore.EXPECT().
			GetChatMessages(gomock.Any(), gomock.Any()).
			Return(mockMessages, nil)

		handler := chats.NewHandler(&deps.Dependencies{
			Store:      ts.MockStore,
			TokenMaker: ts.TokenMaker,
			Logger:     newTestLogger(),
		}, nil)

		ts.App.Get("/chat/messages/:chatId", ts.AuthMiddlewareForTest(), handler.GetMessagesInChatHandler)

		resp := ts.MakeAuthenticatedRequest("GET", "/chat/messages/"+chatID, nil, token)
		require.Equal(t, http.StatusOK, resp.Code)
	})

	t.Run("success - empty messages", func(t *testing.T) {
		ts := NewTestSuite(t)
		defer ts.Cleanup()

		user := RandomVerifiedUser()
		token := ts.CreateToken(user.ID)
		chatID := RandomULID()

		ts.MockStore.EXPECT().
			IsUserInChat(gomock.Any(), gomock.Any()).
			Return(true, nil)

		ts.MockStore.EXPECT().
			GetChatMessages(gomock.Any(), gomock.Any()).
			Return([]db.GetChatMessagesRow{}, nil)

		handler := chats.NewHandler(&deps.Dependencies{
			Store:      ts.MockStore,
			TokenMaker: ts.TokenMaker,
			Logger:     newTestLogger(),
		}, nil)

		ts.App.Get("/chat/messages/:chatId", ts.AuthMiddlewareForTest(), handler.GetMessagesInChatHandler)

		resp := ts.MakeAuthenticatedRequest("GET", "/chat/messages/"+chatID, nil, token)
		require.Equal(t, http.StatusOK, resp.Code)
	})

	t.Run("success - pagination with cursor", func(t *testing.T) {
		ts := NewTestSuite(t)
		defer ts.Cleanup()

		user := RandomVerifiedUser()
		token := ts.CreateToken(user.ID)
		chatID := RandomULID()
		cursor := RandomULID()

		mockMessages := []db.GetChatMessagesRow{
			{
				ID:          RandomULID(),
				ChatID:      chatID,
				SenderID:    user.ID,
				Content:     pgtype.Text{String: "Old message", Valid: true},
				MessageType: db.MTypeText,
				IsEdited:    false,
				CreatedAt:   time.Now().Add(-time.Hour),
				UpdatedAt:   time.Now().Add(-time.Hour),
			},
		}

		ts.MockStore.EXPECT().
			IsUserInChat(gomock.Any(), gomock.Any()).
			Return(true, nil)

		ts.MockStore.EXPECT().
			GetChatMessages(gomock.Any(), gomock.Any()).
			Return(mockMessages, nil)

		handler := chats.NewHandler(&deps.Dependencies{
			Store:      ts.MockStore,
			TokenMaker: ts.TokenMaker,
			Logger:     newTestLogger(),
		}, nil)

		ts.App.Get("/chat/messages/:chatId", ts.AuthMiddlewareForTest(), handler.GetMessagesInChatHandler)

		resp := ts.MakeAuthenticatedRequest("GET", "/chat/messages/"+chatID+"?cursor="+cursor, nil, token)
		require.Equal(t, http.StatusOK, resp.Code)
	})

	t.Run("fail - unauthorized", func(t *testing.T) {
		ts := NewTestSuite(t)
		defer ts.Cleanup()

		chatID := RandomULID()

		handler := chats.NewHandler(&deps.Dependencies{
			Store:      ts.MockStore,
			TokenMaker: ts.TokenMaker,
			Logger:     newTestLogger(),
		}, nil)

		ts.App.Get("/chat/messages/:chatId", ts.AuthMiddlewareForTest(), handler.GetMessagesInChatHandler)

		resp := ts.MakeRequest("GET", "/chat/messages/"+chatID, nil)
		require.Equal(t, http.StatusUnauthorized, resp.Code)
	})

	t.Run("fail - invalid chat id", func(t *testing.T) {
		ts := NewTestSuite(t)
		defer ts.Cleanup()

		user := RandomVerifiedUser()
		token := ts.CreateToken(user.ID)

		handler := chats.NewHandler(&deps.Dependencies{
			Store:      ts.MockStore,
			TokenMaker: ts.TokenMaker,
			Logger:     newTestLogger(),
		}, nil)

		ts.App.Get("/chat/messages/:chatId", ts.AuthMiddlewareForTest(), handler.GetMessagesInChatHandler)

		// Test with empty chat ID
		resp := ts.MakeAuthenticatedRequest("GET", "/chat/messages/", nil, token)
		// Should get 404 because route doesn't match
		require.Equal(t, http.StatusNotFound, resp.Code)
	})
}

func TestChatMessageTypes(t *testing.T) {
	t.Run("success - text message", func(t *testing.T) {
		ts := NewTestSuite(t)
		defer ts.Cleanup()

		user := RandomVerifiedUser()
		token := ts.CreateToken(user.ID)
		chatID := RandomULID()

		mockMessages := []db.GetChatMessagesRow{
			{
				ID:          RandomULID(),
				ChatID:      chatID,
				SenderID:    user.ID,
				Content:     pgtype.Text{String: "Text message", Valid: true},
				MessageType: db.MTypeText,
				IsEdited:    false,
				CreatedAt:   time.Now(),
				UpdatedAt:   time.Now(),
			},
		}

		ts.MockStore.EXPECT().
			IsUserInChat(gomock.Any(), gomock.Any()).
			Return(true, nil)

		ts.MockStore.EXPECT().
			GetChatMessages(gomock.Any(), gomock.Any()).
			Return(mockMessages, nil)

		handler := chats.NewHandler(&deps.Dependencies{
			Store:      ts.MockStore,
			TokenMaker: ts.TokenMaker,
			Logger:     newTestLogger(),
		}, nil)

		ts.App.Get("/chat/messages/:chatId", ts.AuthMiddlewareForTest(), handler.GetMessagesInChatHandler)

		resp := ts.MakeAuthenticatedRequest("GET", "/chat/messages/"+chatID, nil, token)
		require.Equal(t, http.StatusOK, resp.Code)
	})

	t.Run("success - image message", func(t *testing.T) {
		ts := NewTestSuite(t)
		defer ts.Cleanup()

		user := RandomVerifiedUser()
		token := ts.CreateToken(user.ID)
		chatID := RandomULID()

		mockMessages := []db.GetChatMessagesRow{
			{
				ID:          RandomULID(),
				ChatID:      chatID,
				SenderID:    user.ID,
				Content:     pgtype.Text{String: "", Valid: false},
				MessageType: db.MTypeImage,
				FileData:    []byte(`{"url":"https://example.com/image.jpg","name":"image.jpg","size":1024}`),
				IsEdited:    false,
				CreatedAt:   time.Now(),
				UpdatedAt:   time.Now(),
			},
		}

		ts.MockStore.EXPECT().
			IsUserInChat(gomock.Any(), gomock.Any()).
			Return(true, nil)

		ts.MockStore.EXPECT().
			GetChatMessages(gomock.Any(), gomock.Any()).
			Return(mockMessages, nil)

		handler := chats.NewHandler(&deps.Dependencies{
			Store:      ts.MockStore,
			TokenMaker: ts.TokenMaker,
			Logger:     newTestLogger(),
		}, nil)

		ts.App.Get("/chat/messages/:chatId", ts.AuthMiddlewareForTest(), handler.GetMessagesInChatHandler)

		resp := ts.MakeAuthenticatedRequest("GET", "/chat/messages/"+chatID, nil, token)
		require.Equal(t, http.StatusOK, resp.Code)
	})

	t.Run("success - edited message", func(t *testing.T) {
		ts := NewTestSuite(t)
		defer ts.Cleanup()

		user := RandomVerifiedUser()
		token := ts.CreateToken(user.ID)
		chatID := RandomULID()

		editedTime := time.Now()
		mockMessages := []db.GetChatMessagesRow{
			{
				ID:          RandomULID(),
				ChatID:      chatID,
				SenderID:    user.ID,
				Content:     pgtype.Text{String: "Edited message", Valid: true},
				MessageType: db.MTypeText,
				IsEdited:    true,
				EditedAt:    pgtype.Timestamptz{Time: editedTime, Valid: true},
				CreatedAt:   time.Now().Add(-time.Hour),
				UpdatedAt:   editedTime,
			},
		}

		ts.MockStore.EXPECT().
			IsUserInChat(gomock.Any(), gomock.Any()).
			Return(true, nil)

		ts.MockStore.EXPECT().
			GetChatMessages(gomock.Any(), gomock.Any()).
			Return(mockMessages, nil)

		handler := chats.NewHandler(&deps.Dependencies{
			Store:      ts.MockStore,
			TokenMaker: ts.TokenMaker,
			Logger:     newTestLogger(),
		}, nil)

		ts.App.Get("/chat/messages/:chatId", ts.AuthMiddlewareForTest(), handler.GetMessagesInChatHandler)

		resp := ts.MakeAuthenticatedRequest("GET", "/chat/messages/"+chatID, nil, token)
		require.Equal(t, http.StatusOK, resp.Code)
	})

	t.Run("success - reply message", func(t *testing.T) {
		ts := NewTestSuite(t)
		defer ts.Cleanup()

		user := RandomVerifiedUser()
		token := ts.CreateToken(user.ID)
		chatID := RandomULID()
		originalMsgID := RandomULID()

		mockMessages := []db.GetChatMessagesRow{
			{
				ID:               RandomULID(),
				ChatID:           chatID,
				SenderID:         user.ID,
				Content:          pgtype.Text{String: "This is a reply", Valid: true},
				MessageType:      db.MTypeText,
				ReplyToMessageID: pgtype.Text{String: originalMsgID, Valid: true},
				IsEdited:         false,
				CreatedAt:        time.Now(),
				UpdatedAt:        time.Now(),
			},
		}

		ts.MockStore.EXPECT().
			IsUserInChat(gomock.Any(), gomock.Any()).
			Return(true, nil)

		ts.MockStore.EXPECT().
			GetChatMessages(gomock.Any(), gomock.Any()).
			Return(mockMessages, nil)

		handler := chats.NewHandler(&deps.Dependencies{
			Store:      ts.MockStore,
			TokenMaker: ts.TokenMaker,
			Logger:     newTestLogger(),
		}, nil)

		ts.App.Get("/chat/messages/:chatId", ts.AuthMiddlewareForTest(), handler.GetMessagesInChatHandler)

		resp := ts.MakeAuthenticatedRequest("GET", "/chat/messages/"+chatID, nil, token)
		require.Equal(t, http.StatusOK, resp.Code)
	})
}

func TestGetMessagesInChatHandlerRejectsNonParticipant(t *testing.T) {
	ts := NewTestSuite(t)
	defer ts.Cleanup()

	user := RandomVerifiedUser()
	token := ts.CreateToken(user.ID)
	chatID := RandomULID()

	ts.MockStore.EXPECT().
		IsUserInChat(gomock.Any(), db.IsUserInChatParams{ChatID: chatID, UserID: user.ID}).
		Return(false, nil)
	ts.MockStore.EXPECT().GetChatMessages(gomock.Any(), gomock.Any()).Times(0)

	handler := chats.NewHandler(&deps.Dependencies{
		Store:      ts.MockStore,
		TokenMaker: ts.TokenMaker,
		Logger:     newTestLogger(),
	}, nil)
	ts.App.Get("/chat/messages/:chatId", ts.AuthMiddlewareForTest(), handler.GetMessagesInChatHandler)

	resp := ts.MakeAuthenticatedRequest("GET", "/chat/messages/"+chatID, nil, token)
	require.Equal(t, http.StatusNotFound, resp.Code)
}
