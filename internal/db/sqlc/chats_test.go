package db

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/stretchr/testify/require"
	"github.com/witpeek/helpers"
)

func TestCreateChat(t *testing.T) {
	chat := CreateRandomPersonalChat(t)
	require.NotEmpty(t, chat)
}

func CreateRandomPersonalChat(t *testing.T) Chat {
	chatId, err := helpers.GenerateULID()
	require.NoError(t, err)

	user := CreateRandomUserWithoutName(t)

	arg := CreateChatParams{
		ID:        chatId.String(),
		Type:      "personal",
		Name:      pgtype.Text{Valid: false}, // personal chats have no name
		CreatedBy: pgtype.Text{String: user.ID, Valid: true},
	}

	chat, err := testStore.CreateChat(context.Background(), arg)

	require.NoError(t, err)
	require.NotEmpty(t, chat)
	require.Equal(t, chatId.String(), chat.ID)
	require.Equal(t, "personal", chat.Type)
	require.False(t, chat.Name.Valid)
	require.False(t, chat.Description.Valid)
	require.False(t, chat.ImageUrl.Valid)
	require.Equal(t, user.ID, chat.CreatedBy.String)
	require.NotEmpty(t, chat.CreatedAt)
	require.NotEmpty(t, chat.UpdatedAt)

	return chat
}

func CreateRandomGroupChat(t *testing.T) Chat {
	chatId, err := helpers.GenerateULID()
	require.NoError(t, err)

	user := CreateRandomUserWithoutName(t)

	arg := CreateChatParams{
		ID:          chatId.String(),
		Type:        "group",
		Name:        pgtype.Text{String: "Test Group", Valid: true},
		Description: pgtype.Text{String: "A test group chat", Valid: true},
		ImageUrl:    pgtype.Text{String: "https://example.com/group.jpg", Valid: true},
		CreatedBy:   pgtype.Text{String: user.ID, Valid: true},
	}

	chat, err := testStore.CreateChat(context.Background(), arg)

	require.NoError(t, err)
	require.NotEmpty(t, chat)
	require.Equal(t, chatId.String(), chat.ID)
	require.Equal(t, "group", chat.Type)
	require.Equal(t, "Test Group", chat.Name.String)
	require.Equal(t, "A test group chat", chat.Description.String)
	require.Equal(t, "https://example.com/group.jpg", chat.ImageUrl.String)
	require.Equal(t, user.ID, chat.CreatedBy.String)
	require.NotEmpty(t, chat.CreatedAt)
	require.NotEmpty(t, chat.UpdatedAt)

	return chat
}

func TestGetChatByID(t *testing.T) {
	chat1 := CreateRandomPersonalChat(t)
	chat2, err := testStore.GetChatByID(context.Background(), chat1.ID)

	require.NoError(t, err)
	require.NotEmpty(t, chat2)
	require.Equal(t, chat1.ID, chat2.ID)
	require.Equal(t, chat1.Type, chat2.Type)
	require.Equal(t, chat1.Name, chat2.Name)
	require.Equal(t, chat1.CreatedBy, chat2.CreatedBy)
}

func TestUpdateChat(t *testing.T) {
	chat1 := CreateRandomGroupChat(t)

	arg := UpdateChatParams{
		ID:          chat1.ID,
		Name:        pgtype.Text{String: "Updated Group Name", Valid: true},
		Description: pgtype.Text{String: "Updated description", Valid: true},
		ImageUrl:    pgtype.Text{String: "https://example.com/updated.jpg", Valid: true},
	}

	chat2, err := testStore.UpdateChat(context.Background(), arg)

	require.NoError(t, err)
	require.NotEmpty(t, chat2)
	require.Equal(t, chat1.ID, chat2.ID)
	require.Equal(t, "Updated Group Name", chat2.Name.String)
	require.Equal(t, "Updated description", chat2.Description.String)
	require.Equal(t, "https://example.com/updated.jpg", chat2.ImageUrl.String)
	require.NotEqual(t, chat1.UpdatedAt, chat2.UpdatedAt) // updated_at should change
}

func TestDeleteChat(t *testing.T) {
	chat := CreateRandomPersonalChat(t)

	err := testStore.DeleteChat(context.Background(), chat.ID)
	require.NoError(t, err)

	// Verify chat is deleted
	_, err = testStore.GetChatByID(context.Background(), chat.ID)
	require.Error(t, err)
}

func TestAddChatParticipant(t *testing.T) {
	chat := CreateRandomPersonalChat(t)
	user := CreateRandomUserWithoutName(t)

	arg := AddChatParticipantParams{
		ChatID: chat.ID,
		UserID: user.ID,
		Role:   "member",
	}

	participant, err := testStore.AddChatParticipant(context.Background(), arg)

	require.NoError(t, err)
	require.NotEmpty(t, participant)
	require.Equal(t, chat.ID, participant.ChatID)
	require.Equal(t, user.ID, participant.UserID)
	require.Equal(t, "member", participant.Role)
	require.True(t, participant.IsActive)
	require.NotEmpty(t, participant.JoinedAt)
	require.False(t, participant.LeftAt.Valid)
}

func TestGetChatParticipants(t *testing.T) {
	chat := CreateRandomPersonalChat(t)
	user1 := CreateRandomUserWithoutName(t)
	user2 := CreateRandomUserWithoutName(t)

	// Add participants
	testStore.AddChatParticipant(context.Background(), AddChatParticipantParams{
		ChatID: chat.ID,
		UserID: user1.ID,
		Role:   "member",
	})

	testStore.AddChatParticipant(context.Background(), AddChatParticipantParams{
		ChatID: chat.ID,
		UserID: user2.ID,
		Role:   "admin",
	})

	participants, err := testStore.GetChatParticipants(context.Background(), chat.ID)

	require.NoError(t, err)
	require.Len(t, participants, 2)
	require.Equal(t, chat.ID, participants[0].ChatID)
	require.Equal(t, chat.ID, participants[1].ChatID)
}

func TestRemoveChatParticipant(t *testing.T) {
	chat := CreateRandomPersonalChat(t)
	user := CreateRandomUserWithoutName(t)

	// Add participant first
	testStore.AddChatParticipant(context.Background(), AddChatParticipantParams{
		ChatID: chat.ID,
		UserID: user.ID,
		Role:   "member",
	})

	// Remove participant
	arg := RemoveChatParticipantParams{
		ChatID: chat.ID,
		UserID: user.ID,
	}

	participant, err := testStore.RemoveChatParticipant(context.Background(), arg)

	require.NoError(t, err)
	require.NotEmpty(t, participant)
	require.False(t, participant.IsActive)
	require.True(t, participant.LeftAt.Valid)
}

func TestIsUserInChat(t *testing.T) {
	chat := CreateRandomPersonalChat(t)
	user := CreateRandomUserWithoutName(t)

	// User not in chat initially
	exists, err := testStore.IsUserInChat(context.Background(), IsUserInChatParams{
		ChatID: chat.ID,
		UserID: user.ID,
	})
	require.NoError(t, err)
	require.False(t, exists)

	// Add user to chat
	testStore.AddChatParticipant(context.Background(), AddChatParticipantParams{
		ChatID: chat.ID,
		UserID: user.ID,
		Role:   "member",
	})

	// User should be in chat now
	exists, err = testStore.IsUserInChat(context.Background(), IsUserInChatParams{
		ChatID: chat.ID,
		UserID: user.ID,
	})
	require.NoError(t, err)
	require.True(t, exists)
}

func TestGetPersonalChatBetweenUsers(t *testing.T) {
	user1 := CreateRandomUserWithoutName(t)
	user2 := CreateRandomUserWithoutName(t)

	// Create personal chat
	chat := CreateRandomPersonalChat(t)

	// Add both users to the chat
	testStore.AddChatParticipant(context.Background(), AddChatParticipantParams{
		ChatID: chat.ID,
		UserID: user1.ID,
		Role:   "member",
	})

	testStore.AddChatParticipant(context.Background(), AddChatParticipantParams{
		ChatID: chat.ID,
		UserID: user2.ID,
		Role:   "member",
	})

	// Find the personal chat between users
	foundChat, err := testStore.GetPersonalChatBetweenUsers(context.Background(), GetPersonalChatBetweenUsersParams{
		UserID:   user1.ID,
		UserID_2: user2.ID,
	})

	require.NoError(t, err)
	require.NotEmpty(t, foundChat)
	require.Equal(t, chat.ID, foundChat.ID)
	require.Equal(t, "personal", foundChat.Type)
}

func TestGetUserActiveChats(t *testing.T) {
	user := CreateRandomUserWithoutName(t)

	// Create multiple chats and add user to them
	chat1 := CreateRandomPersonalChat(t)
	chat2 := CreateRandomGroupChat(t)

	testStore.AddChatParticipant(context.Background(), AddChatParticipantParams{
		ChatID: chat1.ID,
		UserID: user.ID,
		Role:   "member",
	})

	testStore.AddChatParticipant(context.Background(), AddChatParticipantParams{
		ChatID: chat2.ID,
		UserID: user.ID,
		Role:   "admin",
	})

	chats, err := testStore.GetUserActiveChats(context.Background(), user.ID)

	require.NoError(t, err)
	require.GreaterOrEqual(t, len(chats), 2)
}

func TestCountChatParticipants(t *testing.T) {
	chat := CreateRandomGroupChat(t)
	user1 := CreateRandomUserWithoutName(t)
	user2 := CreateRandomUserWithoutName(t)
	user3 := CreateRandomUserWithoutName(t)

	// Add participants
	testStore.AddChatParticipant(context.Background(), AddChatParticipantParams{
		ChatID: chat.ID,
		UserID: user1.ID,
		Role:   "member",
	})

	testStore.AddChatParticipant(context.Background(), AddChatParticipantParams{
		ChatID: chat.ID,
		UserID: user2.ID,
		Role:   "member",
	})

	testStore.AddChatParticipant(context.Background(), AddChatParticipantParams{
		ChatID: chat.ID,
		UserID: user3.ID,
		Role:   "admin",
	})

	count, err := testStore.CountChatParticipants(context.Background(), chat.ID)

	require.NoError(t, err)
	require.Equal(t, int64(3), count)
}

func TestUpdateParticipantRole(t *testing.T) {
	chat := CreateRandomGroupChat(t)
	user := CreateRandomUserWithoutName(t)

	// Add participant as member
	testStore.AddChatParticipant(context.Background(), AddChatParticipantParams{
		ChatID: chat.ID,
		UserID: user.ID,
		Role:   "member",
	})

	// Update role to admin
	arg := UpdateParticipantRoleParams{
		ChatID: chat.ID,
		UserID: user.ID,
		Role:   "admin",
	}

	participant, err := testStore.UpdateParticipantRole(context.Background(), arg)

	require.NoError(t, err)
	require.NotEmpty(t, participant)
	require.Equal(t, "admin", participant.Role)
}
