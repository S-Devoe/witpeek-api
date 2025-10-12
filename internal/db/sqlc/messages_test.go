package db

import (
	"context"
	"encoding/json"
	"math/rand"
	"strconv"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/stretchr/testify/require"
	"github.com/witpeek/helpers"
)

func TestCreateMessage(t *testing.T) {
	message := CreateRandomTextMessage(t)
	require.NotEmpty(t, message)
}

func CreateRandomUserWithName(t *testing.T) User {
	userId, err := helpers.GenerateULID()
	require.NoError(t, err)

	arg := CreateUserPartialParams{
		ID:              userId.String(),
		PhoneNumber:     helpers.GenerateRandomPhoneNumber(),
		CountryDialCode: "+1",
		Country:         "United States of America",
	}

	user, err := testStore.CreateUserPartial(context.Background(), arg)
	require.NoError(t, err)

	// Update user with name and image
	updateArg := UpdateUserProfileParams{
		ID:        user.ID,
		FirstName: pgtype.Text{String: "FirstName " + user.ID[:8], Valid: true},
		LastName:  pgtype.Text{String: "LastName " + user.ID[:8], Valid: true},
		Username:  pgtype.Text{String: helpers.GenerateRandomUserName() + helpers.GenerateRandomFirstName() + user.ID[:8] + strconv.Itoa(rand.Intn(1000)+1), Valid: true},
		ProfileType: NullUserProfileType{
			UserProfileType: UserProfileTypeResponder,
			Valid:           true,
		},
		ImageUrl: pgtype.Text{String: "https://example.com/avatar.jpg", Valid: true},
		Email:    pgtype.Text{Valid: false},
	}

	updatedUser, err := testStore.UpdateUserProfile(context.Background(), updateArg)
	require.NoError(t, err)

	return User{
		ID:                    updatedUser.ID,
		Name:                  updatedUser.Name,
		PhoneNumber:           updatedUser.PhoneNumber,
		CountryDialCode:       updatedUser.CountryDialCode,
		Country:               updatedUser.Country,
		FullPhoneNumber:       updatedUser.FullPhoneNumber,
		ImageUrl:              updatedUser.ImageUrl,
		Email:                 updatedUser.Email,
		IsPhoneNumberVerified: updatedUser.IsPhoneNumberVerified,
		IsSuspended:           updatedUser.IsSuspended,
		CreatedAt:             updatedUser.CreatedAt,
		UpdatedAt:             updatedUser.UpdatedAt,
	}
}

func CreateRandomTextMessage(t *testing.T) Message {
	messageId, err := helpers.GenerateULID()
	require.NoError(t, err)

	// Create chat and participants
	chat := CreateRandomPersonalChat(t)
	sender := CreateRandomUserWithName(t)
	receiver := CreateRandomUserWithName(t)

	// Add participants to chat
	testStore.AddChatParticipant(context.Background(), AddChatParticipantParams{
		ChatID: chat.ID,
		UserID: sender.ID,
		Role:   "member",
	})

	testStore.AddChatParticipant(context.Background(), AddChatParticipantParams{
		ChatID: chat.ID,
		UserID: receiver.ID,
		Role:   "member",
	})

	arg := CreateMessageParams{
		ID:          messageId.String(),
		ChatID:      chat.ID,
		SenderID:    sender.ID,
		Content:     pgtype.Text{String: "Hello, this is a test message!", Valid: true},
		MessageType: MTypeText,
		FileData:    nil, // No file data for text message
	}

	message, err := testStore.CreateMessage(context.Background(), arg)

	require.NoError(t, err)
	require.NotEmpty(t, message)
	require.Equal(t, messageId.String(), message.ID)
	require.Equal(t, chat.ID, message.ChatID)
	require.Equal(t, sender.ID, message.SenderID)
	require.Equal(t, "Hello, this is a test message!", message.Content.String)
	require.Equal(t, MTypeText, message.MessageType)
	require.Nil(t, message.FileData)
	require.False(t, message.IsEdited)
	require.False(t, message.EditedAt.Valid)
	require.NotEmpty(t, message.CreatedAt)
	require.NotEmpty(t, message.UpdatedAt)

	return message
}

func CreateRandomFileMessage(t *testing.T) Message {
	messageId, err := helpers.GenerateULID()
	require.NoError(t, err)

	// Create chat and participants
	chat := CreateRandomPersonalChat(t)
	sender := CreateRandomUserWithName(t)
	receiver := CreateRandomUserWithName(t)

	// Add participants to chat
	testStore.AddChatParticipant(context.Background(), AddChatParticipantParams{
		ChatID: chat.ID,
		UserID: sender.ID,
		Role:   "member",
	})

	testStore.AddChatParticipant(context.Background(), AddChatParticipantParams{
		ChatID: chat.ID,
		UserID: receiver.ID,
		Role:   "member",
	})

	// Create file data JSON
	fileData := map[string]interface{}{
		"url":       "https://example.com/files/document.pdf",
		"name":      "document.pdf",
		"size":      1048576,
		"mime_type": "application/pdf",
		"metadata":  map[string]interface{}{"pages": 10},
	}

	fileDataJSON, err := json.Marshal(fileData)
	require.NoError(t, err)

	arg := CreateMessageParams{
		ID:          messageId.String(),
		ChatID:      chat.ID,
		SenderID:    sender.ID,
		Content:     pgtype.Text{Valid: false}, // No content for file message
		MessageType: MTypeFile,
		FileData:    fileDataJSON,
	}

	message, err := testStore.CreateMessage(context.Background(), arg)

	require.NoError(t, err)
	require.NotEmpty(t, message)
	require.Equal(t, messageId.String(), message.ID)
	require.Equal(t, chat.ID, message.ChatID)
	require.Equal(t, sender.ID, message.SenderID)
	require.False(t, message.Content.Valid)
	require.Equal(t, MTypeFile, message.MessageType)
	require.NotNil(t, message.FileData)
	require.False(t, message.IsEdited)
	require.NotEmpty(t, message.CreatedAt)
	require.NotEmpty(t, message.UpdatedAt)

	return message
}

func TestGetMessageByID(t *testing.T) {
	message1 := CreateRandomTextMessage(t)
	message2, err := testStore.GetMessageByID(context.Background(), message1.ID)

	require.NoError(t, err)
	require.NotEmpty(t, message2)
	require.Equal(t, message1.ID, message2.ID)
	require.Equal(t, message1.Content, message2.Content)
	require.Equal(t, message1.MessageType, message2.MessageType)
	require.True(t, message2.SenderName.Valid)     // Should have sender name from JOIN
	require.True(t, message2.SenderImageUrl.Valid) // Should have sender image from JOIN
}

func TestGetChatMessages(t *testing.T) {
	// Create multiple messages in the same chat
	message1 := CreateRandomTextMessage(t)

	// Create another message in the same chat
	messageId2, err := helpers.GenerateULID()
	require.NoError(t, err)

	arg2 := CreateMessageParams{
		ID:          messageId2.String(),
		ChatID:      message1.ChatID,
		SenderID:    message1.SenderID,
		Content:     pgtype.Text{String: "Second message", Valid: true},
		MessageType: MTypeText,
		FileData:    nil,
	}

	message2, err := testStore.CreateMessage(context.Background(), arg2)
	require.NoError(t, err)

	// Get messages
	messages, err := testStore.GetChatMessages(context.Background(), GetChatMessagesParams{
		ChatID: message1.ChatID,
		Cursor: "", // Empty string for initial load
		Limit:  10,
	})

	require.NoError(t, err)
	require.GreaterOrEqual(t, len(messages), 2)
	require.Equal(t, message1.ChatID, messages[0].ChatID)
	require.Equal(t, message2.ChatID, messages[1].ChatID)
}

func TestUpdateMessage(t *testing.T) {
	message1 := CreateRandomTextMessage(t)

	arg := UpdateMessageParams{
		ID:       message1.ID,
		Content:  pgtype.Text{String: "Updated message content", Valid: true},
		SenderID: message1.SenderID,
	}

	message2, err := testStore.UpdateMessage(context.Background(), arg)

	require.NoError(t, err)
	require.NotEmpty(t, message2)
	require.Equal(t, message1.ID, message2.ID)
	require.Equal(t, "Updated message content", message2.Content.String)
	require.True(t, message2.IsEdited)
	require.True(t, message2.EditedAt.Valid)
	require.NotEqual(t, message1.UpdatedAt, message2.UpdatedAt)
}

func TestDeleteMessage(t *testing.T) {
	message := CreateRandomTextMessage(t)

	err := testStore.DeleteMessage(context.Background(), DeleteMessageParams{
		ID:       message.ID,
		SenderID: message.SenderID,
	})

	require.NoError(t, err)

	// Verify message is deleted
	_, err = testStore.GetMessageByID(context.Background(), message.ID)
	require.Error(t, err)
}

func TestGetLastMessage(t *testing.T) {
	message1 := CreateRandomTextMessage(t)

	// Create a newer message in the same chat
	messageId2, err := helpers.GenerateULID()
	require.NoError(t, err)

	arg2 := CreateMessageParams{
		ID:          messageId2.String(),
		ChatID:      message1.ChatID,
		SenderID:    message1.SenderID,
		Content:     pgtype.Text{String: "Latest message", Valid: true},
		MessageType: MTypeText,
		FileData:    nil,
	}

	message2, err := testStore.CreateMessage(context.Background(), arg2)
	require.NoError(t, err)

	// Get last message
	lastMessage, err := testStore.GetLastMessage(context.Background(), message1.ChatID)

	require.NoError(t, err)
	require.NotEmpty(t, lastMessage)
	require.Equal(t, message2.ID, lastMessage.ID)
	require.Equal(t, "Latest message", lastMessage.Content.String)
}

func TestGetMessagesByType(t *testing.T) {
	textMessage := CreateRandomTextMessage(t)
	fileMessage := CreateRandomFileMessage(t)

	// Ensure they're in the same chat for testing
	fileMessage.ChatID = textMessage.ChatID

	// Get only text messages
	textMessages, err := testStore.GetMessagesByType(context.Background(), GetMessagesByTypeParams{
		ChatID:      textMessage.ChatID,
		MessageType: MTypeText,
		Cursor:      "", // Empty string for initial load
		Limit:       10,
	})

	require.NoError(t, err)
	require.GreaterOrEqual(t, len(textMessages), 1)
	for _, msg := range textMessages {
		require.Equal(t, MTypeText, msg.MessageType)
	}
}

func TestGetFileMessages(t *testing.T) {
	fileMessage := CreateRandomFileMessage(t)

	messages, err := testStore.GetFileMessages(context.Background(), GetFileMessagesParams{
		ChatID: fileMessage.ChatID,
		Cursor: "", // Empty string for initial load
		Limit:  10,
	})

	require.NoError(t, err)
	require.GreaterOrEqual(t, len(messages), 1)
	for _, msg := range messages {
		require.NotEqual(t, MTypeText, msg.MessageType)
		require.NotNil(t, msg.FileData)
	}
}

func TestCountChatMessages(t *testing.T) {
	message1 := CreateRandomTextMessage(t)

	// Create another message in the same chat
	messageId2, err := helpers.GenerateULID()
	require.NoError(t, err)

	arg2 := CreateMessageParams{
		ID:          messageId2.String(),
		ChatID:      message1.ChatID,
		SenderID:    message1.SenderID,
		Content:     pgtype.Text{String: "Second message", Valid: true},
		MessageType: MTypeText,
		FileData:    nil,
	}

	_, err = testStore.CreateMessage(context.Background(), arg2)
	require.NoError(t, err)

	count, err := testStore.CountChatMessages(context.Background(), message1.ChatID)

	require.NoError(t, err)
	require.GreaterOrEqual(t, count, int64(2))
}

func TestCreateMessageStatus(t *testing.T) {
	message := CreateRandomTextMessage(t)
	user := CreateRandomUserWithName(t)

	arg := CreateMessageStatusParams{
		MessageID: message.ID,
		UserID:    user.ID,
		State:     MessageStateSent,
	}

	status, err := testStore.CreateMessageStatus(context.Background(), arg)

	require.NoError(t, err)
	require.NotEmpty(t, status)
	require.Equal(t, message.ID, status.MessageID)
	require.Equal(t, user.ID, status.UserID)
	require.Equal(t, MessageStateSent, status.State)
	require.NotEmpty(t, status.At)
	require.NotEmpty(t, status.CreatedAt)
}

func TestGetMessageStatus(t *testing.T) {
	message := CreateRandomTextMessage(t)
	user1 := CreateRandomUserWithName(t)
	user2 := CreateRandomUserWithName(t)

	// Create statuses for different users
	testStore.CreateMessageStatus(context.Background(), CreateMessageStatusParams{
		MessageID: message.ID,
		UserID:    user1.ID,
		State:     MessageStateDelivered,
	})

	testStore.CreateMessageStatus(context.Background(), CreateMessageStatusParams{
		MessageID: message.ID,
		UserID:    user2.ID,
		State:     MessageStateRead,
	})

	statuses, err := testStore.GetMessageStatus(context.Background(), message.ID)

	require.NoError(t, err)
	require.GreaterOrEqual(t, len(statuses), 2)
	require.Equal(t, message.ID, statuses[0].MessageID)
	require.True(t, statuses[0].UserName.Valid) // Should have user name from JOIN
}

func TestMarkMessagesAsDelivered(t *testing.T) {
	message1 := CreateRandomTextMessage(t)
	user := CreateRandomUserWithName(t)

	// Add user to the chat as participant
	testStore.AddChatParticipant(context.Background(), AddChatParticipantParams{
		ChatID: message1.ChatID,
		UserID: user.ID,
		Role:   "member",
	})

	// Create another message in the same chat
	messageId2, err := helpers.GenerateULID()
	require.NoError(t, err)

	arg2 := CreateMessageParams{
		ID:          messageId2.String(),
		ChatID:      message1.ChatID,
		SenderID:    message1.SenderID,
		Content:     pgtype.Text{String: "Second message", Valid: true},
		MessageType: MTypeText,
		FileData:    nil,
	}

	_, err = testStore.CreateMessage(context.Background(), arg2)
	require.NoError(t, err)

	// Mark messages as delivered
	err = testStore.MarkMessagesAsDelivered(context.Background(), MarkMessagesAsDeliveredParams{
		UserID: user.ID,
		ChatID: message1.ChatID,
	})

	require.NoError(t, err)

	// Verify messages are marked as delivered
	statuses, err := testStore.GetMessageStatus(context.Background(), message1.ID)
	require.NoError(t, err)

	// Should have at least one status record for our user
	found := false
	for _, status := range statuses {
		if status.UserID == user.ID {
			require.Equal(t, MessageStateDelivered, status.State)
			found = true
			break
		}
	}
	require.True(t, found)
}

func TestMarkMessagesAsRead(t *testing.T) {
	message := CreateRandomTextMessage(t)
	user := CreateRandomUserWithName(t)

	// Add user to the chat as participant
	testStore.AddChatParticipant(context.Background(), AddChatParticipantParams{
		ChatID: message.ChatID,
		UserID: user.ID,
		Role:   "member",
	})

	// Mark messages as read up to this message
	err := testStore.MarkMessagesAsReadUpToMessage(context.Background(), MarkMessagesAsReadUpToMessageParams{
		UserID: user.ID,
		ChatID: message.ChatID,
		ID:     message.ID,
	})

	require.NoError(t, err)

	// Verify message is marked as read
	statuses, err := testStore.GetMessageStatus(context.Background(), message.ID)
	require.NoError(t, err)

	// Should have at least one status record for our user
	found := false
	for _, status := range statuses {
		if status.UserID == user.ID {
			require.Equal(t, MessageStateRead, status.State)
			found = true
			break
		}
	}
	require.True(t, found)
}

func TestGetUnreadMessagesCount(t *testing.T) {
	message := CreateRandomTextMessage(t)
	user := CreateRandomUserWithName(t)

	// Add user to the chat as participant
	testStore.AddChatParticipant(context.Background(), AddChatParticipantParams{
		ChatID: message.ChatID,
		UserID: user.ID,
		Role:   "member",
	})

	// Count unread messages (should be at least 1)
	count, err := testStore.GetUnreadMessagesCount(context.Background(), GetUnreadMessagesCountParams{
		ChatID: message.ChatID,
		UserID: user.ID,
	})

	require.NoError(t, err)
	require.GreaterOrEqual(t, count, int64(1))

	// Mark messages as read up to this message
	testStore.MarkMessagesAsReadUpToMessage(context.Background(), MarkMessagesAsReadUpToMessageParams{
		UserID: user.ID,
		ChatID: message.ChatID,
		ID:     message.ID,
	})

	// Count should be 0 now
	count, err = testStore.GetUnreadMessagesCount(context.Background(), GetUnreadMessagesCountParams{
		ChatID: message.ChatID,
		UserID: user.ID,
	})

	require.NoError(t, err)
	require.Equal(t, int64(0), count)
}

func TestGetUndeliveredMessages(t *testing.T) {
	// Create a user who will receive the message
	receiver := CreateRandomUserWithName(t)
	sender := CreateRandomUserWithName(t)

	// Create a chat with both users
	chat := CreateRandomPersonalChat(t)

	// Add both users to the chat
	testStore.AddChatParticipant(context.Background(), AddChatParticipantParams{
		ChatID: chat.ID,
		UserID: sender.ID,
		Role:   "member",
	})

	testStore.AddChatParticipant(context.Background(), AddChatParticipantParams{
		ChatID: chat.ID,
		UserID: receiver.ID,
		Role:   "member",
	})

	// Create a message from sender (not delivered to receiver yet)
	messageId, err := helpers.GenerateULID()
	require.NoError(t, err)

	arg := CreateMessageParams{
		ID:          messageId.String(),
		ChatID:      chat.ID,
		SenderID:    sender.ID,
		Content:     pgtype.Text{String: "Undelivered message", Valid: true},
		MessageType: MTypeText,
		FileData:    nil,
	}

	message, err := testStore.CreateMessage(context.Background(), arg)
	require.NoError(t, err)

	// Get undelivered messages for the receiver (should include our message)
	messages, err := testStore.GetUndeliveredMessages(context.Background(), receiver.ID)

	require.NoError(t, err)
	require.GreaterOrEqual(t, len(messages), 1)

	// Verify our message is in the undelivered list
	found := false
	for _, msg := range messages {
		if msg.ID == message.ID {
			found = true
			break
		}
	}
	require.True(t, found)
}

func TestSearchMessagesByContent(t *testing.T) {
	// Create message with specific content
	messageId, err := helpers.GenerateULID()
	require.NoError(t, err)

	chat := CreateRandomPersonalChat(t)
	sender := CreateRandomUserWithName(t)
	searcher := CreateRandomUserWithName(t)

	// Add participants to chat
	testStore.AddChatParticipant(context.Background(), AddChatParticipantParams{
		ChatID: chat.ID,
		UserID: sender.ID,
		Role:   "member",
	})

	testStore.AddChatParticipant(context.Background(), AddChatParticipantParams{
		ChatID: chat.ID,
		UserID: searcher.ID,
		Role:   "member",
	})

	searchTerm := "unique search term"
	arg := CreateMessageParams{
		ID:          messageId.String(),
		ChatID:      chat.ID,
		SenderID:    sender.ID,
		Content:     pgtype.Text{String: "This message contains a " + searchTerm + " for testing", Valid: true},
		MessageType: MTypeText,
		FileData:    nil,
	}

	message, err := testStore.CreateMessage(context.Background(), arg)
	require.NoError(t, err)

	// Search for messages
	results, err := testStore.SearchMessagesByContent(context.Background(), SearchMessagesByContentParams{
		UserID:     searcher.ID,
		SearchTerm: pgtype.Text{String: searchTerm, Valid: true},
		Cursor:     "", // Empty string for initial load
		Limit:      10,
	})

	require.NoError(t, err)
	require.GreaterOrEqual(t, len(results), 1)

	// Verify our message is in the results
	found := false
	for _, result := range results {
		if result.ID == message.ID {
			require.Contains(t, result.Content.String, searchTerm)
			found = true
			break
		}
	}
	require.True(t, found)
}

func TestMessageReplies(t *testing.T) {
	originalMessage := CreateRandomTextMessage(t)

	// Create a reply to the original message
	replyId, err := helpers.GenerateULID()
	require.NoError(t, err)

	replyArg := CreateMessageParams{
		ID:               replyId.String(),
		ChatID:           originalMessage.ChatID,
		SenderID:         originalMessage.SenderID,
		Content:          pgtype.Text{String: "This is a reply", Valid: true},
		MessageType:      MTypeText,
		FileData:         nil,
		ReplyToMessageID: pgtype.Text{String: originalMessage.ID, Valid: true},
	}

	reply, err := testStore.CreateMessage(context.Background(), replyArg)
	require.NoError(t, err)
	require.Equal(t, originalMessage.ID, reply.ReplyToMessageID.String)

	// Get replies to the original message
	replies, err := testStore.GetMessageReplies(context.Background(), pgtype.Text{String: originalMessage.ID, Valid: true})

	require.NoError(t, err)
	require.GreaterOrEqual(t, len(replies), 1)
	require.Equal(t, reply.ID, replies[0].ID)
	require.Equal(t, originalMessage.ID, replies[0].ReplyToMessageID.String)
}
