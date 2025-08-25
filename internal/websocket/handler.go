package ws

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/gofiber/contrib/websocket"
	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/oklog/ulid"
	"github.com/witpeek/helpers"
	db "github.com/witpeek/internal/db/sqlc"
	"github.com/witpeek/internal/deps"
)

type WSServer struct {
	Deps                      *deps.Dependencies
	Hub                       HubInterface // Changed from *Hub to HubInterface
	BatchReadReceiptProcessor *BatchedReadReceiptProcessor
	ServerID                  string // Unique server ID to prevent Redis echo
}

func NewWSServer(h HubInterface, deps *deps.Dependencies) *WSServer {
	// Generate unique server ID
	serverID, _ := helpers.GenerateULID()

	server := &WSServer{
		Hub:                       h,
		Deps:                      deps,
		BatchReadReceiptProcessor: NewBatchedReadReceiptProcessor(deps),
		ServerID:                  serverID.String(),
	}
	// Set the server reference in the hub for message handling
	h.SetWSServer(server)
	return server
}

// HandleWebSocket upgrades HTTP connection to WebSocket and manages client
func (s *WSServer) HandleWebSocket() fiber.Handler {
	return websocket.New(func(c *websocket.Conn) {
		// Get token from query parameter
		tokenStr := c.Query("token")
		if tokenStr == "" {
			log.Printf("Missing token parameter in WebSocket request")
			c.WriteMessage(websocket.TextMessage, []byte(`{"error":"Missing token parameter","code":"MISSING_TOKEN"}`))
			return
		}

		payload, err := s.Deps.TokenMaker.VerifyToken(tokenStr)
		if err != nil {
			log.Printf("Token verification failed: %v", err)
			c.WriteMessage(websocket.TextMessage, []byte(`{"error":"Invalid or expired token","code":"INVALID_TOKEN","details":"`+err.Error()+`"}`))
			return
		}

		userID, err := ulid.Parse(payload.Sub)
		if err != nil {
			log.Printf("Invalid user ID format: %v", err)
			c.WriteMessage(websocket.TextMessage, []byte(`{"error":"Invalid user ID format","code":"INVALID_USER_ID","details":"`+err.Error()+`"}`))
			return
		}

		// Create new client
		client := NewClient(userID, s.Hub, c)

		// Register client with hub using interface method
		s.Hub.RegisterClient(client)

		// Notify that user is online
		s.NotifyUserOnline(userID)

		// Deliver any offline messages from database
		s.deliverUndeliveredMessagesFromDB(userID)

		// Start pumps in separate goroutines
		go client.writePump()
		client.readPump(s.Hub) // This blocks until connection closes

		// Notify that user is offline when connection closes
		s.NotifyUserOffline(userID)
	})
}

// Example usage functions

// SendPersonalMessage sends a direct message between two users and saves to database
func (s *WSServer) SendPersonalMessage(fromUserID, toUserID ulid.ULID, content string) error {
	return s.SendPersonalMessageWithID(ulid.ULID{}, fromUserID, toUserID, content)
}

// SendPersonalMessageWithID sends a direct message with a specific ID (for WebSocket messages)
func (s *WSServer) SendPersonalMessageWithID(messageID ulid.ULID, fromUserID, toUserID ulid.ULID, content string) error {

	// Generate message ID if not provided
	if messageID.String() == "00000000000000000000000000" {
		var err error
		messageID, err = helpers.GenerateULID()
		if err != nil {
			log.Printf("Failed to generate message ID: %v", err)
			return err
		}
	}

	// Find or create personal chat between users
	chatID, err := s.findOrCreatePersonalChat(fromUserID, toUserID)
	if err != nil {
		log.Printf("Failed to find/create personal chat: %v", err)
		return err
	}

	// Save message to database
	dbMessage, err := s.saveMessageToDB(db.CreateMessageParams{
		ID:          messageID.String(),
		ChatID:      chatID,
		SenderID:    fromUserID.String(),
		Content:     pgtype.Text{String: content, Valid: true},
		MessageType: db.MTypeText,
		FileData:    nil,
	})
	if err != nil {
		log.Printf("Failed to save message to database: %v", err)
		return err
	}

	// Create WebSocket message
	message := Message{
		ID:        messageID,
		Type:      MessageTypeChat,
		ChatType:  ChatTypePersonal,
		Content:   content,
		From:      fromUserID,
		To:        &toUserID,
		Timestamp: dbMessage.CreatedAt,
	}

	// Check if recipient is online
	isRecipientOnline := s.Hub.IsUserOnline(toUserID)

	if isRecipientOnline {
		// User is online, send via WebSocket
		s.SendToUserDistributed(toUserID, message)

		// Check if user is actively viewing this chat
		isActivelyViewing := s.Hub.IsUserActivelyViewingChat(toUserID, chatID)

		if isActivelyViewing {
			// Auto-mark as read since user is viewing the chat
			s.markMessageAsRead(dbMessage.ID, toUserID.String())
		} else {
			// Mark as delivered only
			s.markMessageAsDelivered(dbMessage.ID, toUserID.String())
		}
	} else {
		// User is offline, they'll get it when they come online
		// Create message_status entry with 'sent' state so GetUndeliveredMessages finds it
		err := s.markMessageAsSent(dbMessage.ID, toUserID.String())
		if err != nil {
			log.Printf("Failed to mark message as sent for offline user %s: %v", toUserID, err)
		}
	}

	return nil
}

// SendPersonalFileMessage sends a file message between two users and saves to database
func (s *WSServer) SendPersonalFileMessage(fromUserID, toUserID ulid.ULID, file FileAttachment, caption string) error {
	return s.SendPersonalFileMessageWithID(ulid.ULID{}, fromUserID, toUserID, file, caption)
}

// SendPersonalFileMessageWithID sends a file message with a specific ID (for WebSocket messages)
func (s *WSServer) SendPersonalFileMessageWithID(messageID ulid.ULID, fromUserID, toUserID ulid.ULID, file FileAttachment, caption string) error {
	// Generate message ID if not provided
	if messageID.String() == "00000000000000000000000000" {
		var err error
		messageID, err = helpers.GenerateULID()
		if err != nil {
			log.Printf("Failed to generate message ID: %v", err)
			return err
		}
	}

	// Find or create personal chat between users
	chatID, err := s.findOrCreatePersonalChat(fromUserID, toUserID)
	if err != nil {
		log.Printf("Failed to find/create personal chat: %v", err)
		return err
	}

	// Create file data JSON
	fileData := map[string]interface{}{
		"fileUrl":  file.FileUrl,
		"name":     file.FileName,
		"size":     file.FileSize,
		"mimeType": file.MimeType,
	}
	fileDataJSON, err := json.Marshal(fileData)
	if err != nil {
		log.Printf("Failed to marshal file data: %v", err)
		return err
	}

	// Determine message type based on MIME type
	var messageType db.MType
	if file.MimeType != "" && len(file.MimeType) >= 5 {
		switch {
		case file.MimeType[:5] == "image":
			messageType = db.MTypeImage
		case file.MimeType[:5] == "video":
			messageType = db.MTypeVideo
		case file.MimeType[:5] == "audio":
			messageType = db.MTypeAudio
		default:
			messageType = db.MTypeFile
		}
	} else {
		// Default to file type if MIME type is empty or invalid
		messageType = db.MTypeFile
		log.Printf("Warning: Empty or invalid MIME type '%s' for file, defaulting to 'file' type", file.MimeType)
	}

	// Save message to database
	dbMessage, err := s.saveMessageToDB(db.CreateMessageParams{
		ID:          messageID.String(),
		ChatID:      chatID,
		SenderID:    fromUserID.String(),
		Content:     pgtype.Text{String: caption, Valid: caption != ""},
		MessageType: messageType,
		FileData:    fileDataJSON,
	})
	if err != nil {
		log.Printf("Failed to save file message to database: %v", err)
		return err
	}

	// Create WebSocket message
	message := Message{
		ID:        messageID,
		Type:      MessageTypeFile,
		ChatType:  ChatTypePersonal,
		Content:   caption,
		File:      &file,
		From:      fromUserID,
		To:        &toUserID,
		Timestamp: dbMessage.CreatedAt,
	}

	// Check if recipient is online
	isRecipientOnline := s.Hub.IsUserOnline(toUserID)

	if isRecipientOnline {
		// User is online, send via WebSocket
		s.SendToUserDistributed(toUserID, message)

		// Check if user is actively viewing this chat
		isActivelyViewing := s.Hub.IsUserActivelyViewingChat(toUserID, chatID)

		if isActivelyViewing {
			// Auto-mark as read since user is viewing the chat
			s.markMessageAsRead(dbMessage.ID, toUserID.String())
		} else {
			// Mark as delivered only
			s.markMessageAsDelivered(dbMessage.ID, toUserID.String())
		}
	} else {
		// User is offline, they'll get it when they come online
		log.Printf("User %s is offline, file message will be delivered when they connect", toUserID)
		// Create message_status entry with 'sent' state so GetUndeliveredMessages finds it
		err := s.markMessageAsSent(dbMessage.ID, toUserID.String())
		if err != nil {
			log.Printf("Failed to mark file message as sent for offline user %s: %v", toUserID, err)
		}
	}

	// Don't send back to sender - they already have it locally
	return nil
}

// SendGroupMessage sends a message to a group chat room and saves to database
func (s *WSServer) SendGroupMessage(fromUserID ulid.ULID, roomID, content string) error {
	// Generate message ID
	messageID, err := helpers.GenerateULID()
	if err != nil {
		log.Printf("Failed to generate message ID: %v", err)
		return err
	}

	// Save message to database
	dbMessage, err := s.saveMessageToDB(db.CreateMessageParams{
		ID:          messageID.String(),
		ChatID:      roomID,
		SenderID:    fromUserID.String(),
		Content:     pgtype.Text{String: content, Valid: true},
		MessageType: db.MTypeText,
		FileData:    nil,
	})
	if err != nil {
		log.Printf("Failed to save group message to database: %v", err)
		return err
	}

	// Create WebSocket message
	message := Message{
		ID:        messageID,
		Type:      MessageTypeChat,
		ChatType:  ChatTypeGroup,
		Content:   content,
		From:      fromUserID,
		RoomID:    &roomID,
		Timestamp: dbMessage.CreatedAt,
	}

	// Send to all other participants in the room (from DB participants) - not including sender
	participants, err := s.Deps.Store.GetChatParticipants(context.Background(), roomID)
	if err != nil {
		log.Printf("Failed to get chat participants for room %s: %v", roomID, err)
		return err
	}
	for _, p := range participants {
		if p.UserID == fromUserID.String() {
			continue // Skip sender
		}
		pid, err := ulid.Parse(p.UserID)
		if err == nil {
			s.SendToUserDistributed(pid, message)
		}
	}
	return nil
}

// SendGroupFileMessage sends a file message to a group chat room and saves to database
func (s *WSServer) SendGroupFileMessage(fromUserID ulid.ULID, roomID string, file FileAttachment, caption string) error {
	// Generate message ID
	messageID, err := helpers.GenerateULID()
	if err != nil {
		log.Printf("Failed to generate message ID: %v", err)
		return err
	}

	// Create file data JSON
	fileData := map[string]interface{}{
		"fileUrl":  file.FileUrl,
		"name":     file.FileName,
		"size":     file.FileSize,
		"mimeType": file.MimeType,
	}
	fileDataJSON, err := json.Marshal(fileData)
	if err != nil {
		log.Printf("Failed to marshal file data: %v", err)
		return err
	}

	// Determine message type based on MIME type
	var messageType db.MType
	if file.MimeType != "" && len(file.MimeType) >= 5 {
		switch {
		case file.MimeType[:5] == "image":
			messageType = db.MTypeImage
		case file.MimeType[:5] == "video":
			messageType = db.MTypeVideo
		case file.MimeType[:5] == "audio":
			messageType = db.MTypeAudio
		default:
			messageType = db.MTypeFile
		}
	} else {
		// Default to file type if MIME type is empty or invalid
		messageType = db.MTypeFile
		log.Printf("Warning: Empty or invalid MIME type '%s' for file, defaulting to 'file' type", file.MimeType)
	}

	// Save message to database
	dbMessage, err := s.saveMessageToDB(db.CreateMessageParams{
		ID:          messageID.String(),
		ChatID:      roomID,
		SenderID:    fromUserID.String(),
		Content:     pgtype.Text{String: caption, Valid: caption != ""},
		MessageType: messageType,
		FileData:    fileDataJSON,
	})
	if err != nil {
		log.Printf("Failed to save group file message to database: %v", err)
		return err
	}

	// Create WebSocket message
	message := Message{
		ID:        messageID,
		Type:      MessageTypeFile,
		ChatType:  ChatTypeGroup,
		Content:   caption,
		File:      &file,
		From:      fromUserID,
		RoomID:    &roomID,
		Timestamp: dbMessage.CreatedAt,
	}

	// Send to all other participants in the room (from DB participants) - not including sender
	participants, err := s.Deps.Store.GetChatParticipants(context.Background(), roomID)
	if err != nil {
		log.Printf("Failed to get chat participants for room %s: %v", roomID, err)
		return err
	}
	for _, p := range participants {
		if p.UserID == fromUserID.String() {
			continue // Skip sender
		}
		pid, err := ulid.Parse(p.UserID)
		if err == nil {
			s.SendToUserDistributed(pid, message)
		}
	}
	return nil
}

// NotifyUserOnline sends online status to users who have chats with this user
func (s *WSServer) NotifyUserOnline(userID ulid.ULID) {
	message := Message{
		Type:      MessageTypeUserOnline,
		From:      userID,
		Timestamp: time.Now(),
	}
	messageID, _ := ulid.New(ulid.Now(), nil)
	message.ID = messageID

	// Get all users who have active chats with this user
	relatedUsers := s.getUsersWithActiveChats(userID)

	// Send status update only to users with existing relationships
	for _, relatedUserID := range relatedUsers {
		s.SendToUserDistributed(relatedUserID, message)
	}
}

// NotifyUserOffline sends offline status when user disconnects
func (s *WSServer) NotifyUserOffline(userID ulid.ULID) {
	message := Message{
		Type:      MessageTypeUserOffline,
		From:      userID,
		Timestamp: time.Now(),
	}
	messageID, _ := ulid.New(ulid.Now(), nil)
	message.ID = messageID

	// Get all users who have active chats with this user
	relatedUsers := s.getUsersWithActiveChats(userID)

	// Send status update only to users with existing relationships
	for _, relatedUserID := range relatedUsers {
		s.SendToUserDistributed(relatedUserID, message)
	}
}

// storeOfflineMessage stores a message for offline users using Redis
func (s *WSServer) storeOfflineMessage(userID ulid.ULID, message Message) {
	if s.Deps.RedisClient == nil {
		log.Printf("Redis not available, cannot store offline message for user %s", userID)
		return
	}

	// Store message in Redis with user-specific key
	key := "offline_messages:" + userID.String()
	messageData, err := json.Marshal(message)
	if err != nil {
		log.Printf("Failed to marshal message for offline storage: %v", err)
		return
	}

	// Add message to Redis list (LPUSH for newest first)
	err = s.Deps.RedisClient.LPush(context.Background(), key, messageData).Err()
	if err != nil {
		log.Printf("Failed to store offline message in Redis: %v", err)
		return
	}

	// Set expiration for offline messages (7 days)
	s.Deps.RedisClient.Expire(context.Background(), key, 7*24*time.Hour)

	log.Printf("Stored offline message for user %s", userID)
}

// deliverOfflineMessages delivers stored offline messages when user comes online
func (s *WSServer) deliverOfflineMessages(userID ulid.ULID) {
	if s.Deps.RedisClient == nil {
		return
	}

	key := "offline_messages:" + userID.String()

	// Get all offline messages for this user
	messages, err := s.Deps.RedisClient.LRange(context.Background(), key, 0, -1).Result()
	if err != nil {
		log.Printf("Failed to retrieve offline messages for user %s: %v", userID, err)
		return
	}

	if len(messages) == 0 {
		return
	}

	// Deliver messages in reverse order (oldest first)
	for i := len(messages) - 1; i >= 0; i-- {
		var message Message
		if err := json.Unmarshal([]byte(messages[i]), &message); err != nil {
			log.Printf("Failed to unmarshal offline message: %v", err)
			continue
		}

		// Send the offline message to the now-online user
		s.SendToUserDistributed(userID, message)
	}

	// Clear delivered messages from Redis
	s.Deps.RedisClient.Del(context.Background(), key)
}

// Database Helper Functions

// FindOrCreatePersonalChat - public method for REST API access
func (s *WSServer) FindOrCreatePersonalChat(user1ID, user2ID ulid.ULID) (string, error) {
	return s.findOrCreatePersonalChat(user1ID, user2ID)
}

// findOrCreatePersonalChat finds existing personal chat or creates a new one
func (s *WSServer) findOrCreatePersonalChat(user1ID, user2ID ulid.ULID) (string, error) {
	// Try to find existing personal chat between these users
	chat, err := s.Deps.Store.GetPersonalChatBetweenUsers(context.Background(), db.GetPersonalChatBetweenUsersParams{
		UserID:   user1ID.String(),
		UserID_2: user2ID.String(),
	})

	if err == nil {
		// Chat exists
		return chat.ID, nil
	}

	// Chat doesn't exist, create new one
	chatID, err := helpers.GenerateULID()
	if err != nil {
		return "", err
	}

	// Create the chat
	newChat, err := s.Deps.Store.CreateChat(context.Background(), db.CreateChatParams{
		ID:   chatID.String(),
		Type: "personal",
	})
	if err != nil {
		return "", err
	}

	// Add both users as participants
	_, err = s.Deps.Store.AddChatParticipant(context.Background(), db.AddChatParticipantParams{
		ChatID: newChat.ID,
		UserID: user1ID.String(),
		Role:   "member",
	})
	if err != nil {
		return "", err
	}

	_, err = s.Deps.Store.AddChatParticipant(context.Background(), db.AddChatParticipantParams{
		ChatID: newChat.ID,
		UserID: user2ID.String(),
		Role:   "member",
	})
	if err != nil {
		return "", err
	}

	return newChat.ID, nil
}

// saveMessageToDB saves a message to the database
func (s *WSServer) saveMessageToDB(params db.CreateMessageParams) (db.Message, error) {
	return s.Deps.Store.CreateMessage(context.Background(), params)
}

// markMessageAsDelivered marks a message as delivered for a specific user
func (s *WSServer) markMessageAsDelivered(messageID, userID string) error {
	_, err := s.Deps.Store.CreateMessageStatus(context.Background(), db.CreateMessageStatusParams{
		MessageID: messageID,
		UserID:    userID,
		State:     db.MessageStateDelivered,
	})
	return err
}

// markMessageAsSent marks a message as sent for a specific user (for offline users)
func (s *WSServer) markMessageAsSent(messageID, userID string) error {
	_, err := s.Deps.Store.CreateMessageStatus(context.Background(), db.CreateMessageStatusParams{
		MessageID: messageID,
		UserID:    userID,
		State:     db.MessageStateSent,
	})
	return err
}

// markMessagesAsSentBulk marks multiple messages as sent for offline users using bulk insert
func (s *WSServer) markMessagesAsSentBulk(messageIDs []string, userIDs []string) error {
	if len(messageIDs) != len(userIDs) {
		return fmt.Errorf("messageIDs and userIDs slices must have the same length")
	}

	// Prepare states slice - all 'sent' for offline users
	states := make([]db.MessageState, len(messageIDs))
	for i := range states {
		states[i] = db.MessageStateSent
	}

	// Use the new scalable BulkCreateMessageStatus function
	err := s.Deps.Store.BulkCreateMessageStatus(context.Background(), db.BulkCreateMessageStatusParams{
		MessageIds: messageIDs, // message_ids
		UserIds:    userIDs,    // user_ids
		States:     states,     // states (all 'sent')
	})

	if err != nil {
		log.Printf("Failed to bulk mark %d messages as sent: %v", len(messageIDs), err)
		return err
	}

	log.Printf("Successfully bulk marked %d messages as sent for offline users", len(messageIDs))
	return nil
}

// markMessageAsRead marks a message as read for a specific user
func (s *WSServer) markMessageAsRead(messageID, userID string) error {
	_, err := s.Deps.Store.CreateMessageStatus(context.Background(), db.CreateMessageStatusParams{
		MessageID: messageID,
		UserID:    userID,
		State:     db.MessageStateRead,
	})
	return err
}

// deliverUndeliveredMessages delivers messages from database when user comes online
func (s *WSServer) deliverUndeliveredMessagesFromDB(userID ulid.ULID) {

	// Get undelivered messages from database
	messages, err := s.Deps.Store.GetUndeliveredMessages(context.Background(), userID.String())
	if err != nil {
		log.Printf("Failed to get undelivered messages for user %s: %v", userID, err)
		return
	}

	if len(messages) == 0 {
		return
	}

	// Convert DB messages to WebSocket messages and send them
	for _, dbMsg := range messages {
		var msgType MessageType
		switch dbMsg.MessageType {
		case db.MTypeText:
			msgType = MessageTypeChat
		case db.MTypeFile, db.MTypeImage, db.MTypeVideo, db.MTypeAudio:
			msgType = MessageTypeFile
		default:
			msgType = MessageTypeChat
		}

		// Parse sender ID
		senderID, err := ulid.Parse(dbMsg.SenderID)
		if err != nil {
			log.Printf("Invalid sender ID: %v", err)
			continue
		}

		// Create WebSocket message
		wsMessage := Message{
			ID:        ulid.MustParse(dbMsg.ID),
			Type:      msgType,
			ChatType:  ChatTypePersonal, // Assuming personal for now
			Content:   dbMsg.Content.String,
			From:      senderID,
			To:        &userID,
			Timestamp: dbMsg.CreatedAt,
		}

		// Handle file data if it exists
		if dbMsg.FileData != nil {
			var fileData map[string]interface{}
			if err := json.Unmarshal(dbMsg.FileData, &fileData); err == nil {
				wsMessage.File = &FileAttachment{
					FileUrl:  fileData["fileUrl"].(string),
					FileName: fileData["name"].(string),
					FileSize: int64(fileData["size"].(float64)),
					MimeType: fileData["mimeType"].(string),
				}
			}
		}

		// Enrich message with sender information
		s.enrichMessageWithSenderInfo(&wsMessage)

		// Send the message to the user (they are now online)
		s.SendToUserDistributed(userID, wsMessage)
	}

	// Mark all undelivered messages as delivered (not read) for this user
	err = s.Deps.Store.MarkMessagesAsDeliveredForUser(context.Background(), userID.String())
	if err != nil {
		log.Printf("Failed to mark messages as delivered for user %s: %v", userID, err)
	}
}

// HandleMarkMessagesAsReadUpTo marks messages as read up to a specific message ID
// Now uses batch processing for better performance at scale
func (s *WSServer) HandleMarkMessagesAsReadUpTo(userID ulid.ULID, chatID, lastReadMessageID string) error {
	// Use the new batched processor instead of direct DB call
	s.BatchReadReceiptProcessor.AddReadReceipt(userID, chatID, lastReadMessageID)

	// Notify other participants that messages have been read
	s.notifyMessageStatusUpdate(userID, chatID, "read")
	return nil
} // notifyMessageStatusUpdate notifies other chat participants about message status changes
func (s *WSServer) notifyMessageStatusUpdate(userID ulid.ULID, chatID, status string) {
	// Get chat participants
	participants, err := s.Deps.Store.GetChatParticipants(context.Background(), chatID)
	if err != nil {
		log.Printf("Failed to get chat participants for status update: %v", err)
		return
	}

	// Create status update message
	statusMessage := Message{
		Type:      MessageTypeStatusUpdate,
		From:      userID,
		Content:   status,
		Timestamp: time.Now(),
	}
	statusMsgID, _ := ulid.New(ulid.Now(), nil)
	statusMessage.ID = statusMsgID

	// Send to all other participants
	for _, participant := range participants {
		if participant.UserID != userID.String() {
			participantID, err := ulid.Parse(participant.UserID)
			if err == nil {
				s.SendToUserDistributed(participantID, statusMessage)
			}
		}
	}
}

// HandleTypingIndicator handles typing indicator messages
func (s *WSServer) HandleTypingIndicator(fromUserID ulid.ULID, chatID string, isTyping bool) {
	log.Printf("HandleTypingIndicator: from %s, chatID: %s, isTyping: %v", fromUserID, chatID, isTyping)

	// First check if this is a group chat by getting chat info
	chat, err := s.Deps.Store.GetChatByID(context.Background(), chatID)
	if err != nil {

		s.handlePersonalChatTypingIndicator(fromUserID, chatID, isTyping)
		return
	}

	// Handle based on chat type
	if chat.Type == "personal" {
		// For personal chats, get participants from chat_participants table
		participants, err := s.Deps.Store.GetChatParticipants(context.Background(), chatID)
		if err != nil {
			log.Printf("Failed to get personal chat participants for typing indicator: %v", err)
			return
		}
		log.Printf("Found %d participants for personal chat typing indicator in chat %s", len(participants), chatID)
		s.sendTypingIndicatorToParticipants(fromUserID, chatID, isTyping, participants)
	} else {
		// For group chats, get participants from chat_participants table
		participants, err := s.Deps.Store.GetChatParticipants(context.Background(), chatID)
		if err != nil {
			log.Printf("Failed to get group chat participants for typing indicator: %v", err)
			return
		}
		log.Printf("Found %d participants for group chat typing indicator in chat %s", len(participants), chatID)
		s.sendTypingIndicatorToParticipants(fromUserID, chatID, isTyping, participants)
	}
}

// handlePersonalChatTypingIndicator handles typing indicators for personal chats where chatID might be the other user's ID
func (s *WSServer) handlePersonalChatTypingIndicator(fromUserID ulid.ULID, chatID string, isTyping bool) {
	// Try to parse chatID as a user ID (common pattern for personal chats)
	toUserID, err := ulid.Parse(chatID)
	if err != nil {
		log.Printf("ChatID %s is not a valid user ID for personal chat typing indicator", chatID)
		return
	}

	// Create typing indicator message
	var msgType MessageType
	if isTyping {
		msgType = MessageTypeTypingStart
	} else {
		msgType = MessageTypeTypingStop
	}

	typingMessage := Message{
		Type:      msgType,
		From:      fromUserID,
		RoomID:    &chatID, // Include chatID in the message
		Timestamp: time.Now(),
	}
	typingMsgID, _ := ulid.New(ulid.Now(), nil)
	typingMessage.ID = typingMsgID

	s.SendToUserDistributed(toUserID, typingMessage)
}

// sendTypingIndicatorToParticipants sends typing indicator to all participants except sender
func (s *WSServer) sendTypingIndicatorToParticipants(fromUserID ulid.ULID, chatID string, isTyping bool, participants []db.GetChatParticipantsRow) {
	// Create typing indicator message
	var msgType MessageType
	if isTyping {
		msgType = MessageTypeTypingStart
	} else {
		msgType = MessageTypeTypingStop
	}

	typingMessage := Message{
		Type:      msgType,
		From:      fromUserID,
		RoomID:    &chatID, // Include chatID in the message
		Timestamp: time.Now(),
	}
	typingMsgID, _ := ulid.New(ulid.Now(), nil)
	typingMessage.ID = typingMsgID

	// Send to all other participants
	for _, participant := range participants {
		if participant.UserID != fromUserID.String() {
			participantID, err := ulid.Parse(participant.UserID)
			if err == nil {
				log.Printf("Sending typing indicator to participant %s", participantID)
				s.SendToUserDistributed(participantID, typingMessage)
			}
		}
	}
}

// Pagination Handler Functions

// HandleGetMessages handles requests for paginated message history
func (s *WSServer) HandleGetMessages(userID ulid.ULID, request GetMessagesRequest) error {
	// Set default limit if not provided
	if request.Limit <= 0 {
		request.Limit = DefaultMessagePageSize
	}

	// Verify user has access to the chat
	participants, err := s.Deps.Store.GetChatParticipants(context.Background(), request.ChatID)
	if err != nil {
		log.Printf("Failed to get chat participants: %v", err)
		return err
	}

	// Check if user is a participant
	userIsParticipant := false
	for _, participant := range participants {
		if participant.UserID == userID.String() {
			userIsParticipant = true
			break
		}
	}

	if !userIsParticipant {
		log.Printf("User %s is not a participant in chat %s", userID, request.ChatID)
		return err
	}

	// Get messages from database with cursor pagination
	messages, err := s.Deps.Store.GetChatMessages(context.Background(), db.GetChatMessagesParams{
		ChatID: request.ChatID,
		Cursor: request.Cursor,
		Limit:  request.Limit + 1, // Request one extra to check if there are more
	})
	if err != nil {
		log.Printf("Failed to get chat messages: %v", err)
		return err
	}

	// Convert DB messages to WebSocket messages
	var wsMessages []Message
	hasMore := false
	nextCursor := ""

	// Check if we have more messages than requested
	if int32(len(messages)) > request.Limit {
		hasMore = true
		messages = messages[:request.Limit] // Remove the extra message
	}

	// Convert messages and determine next cursor
	for i, dbMsg := range messages {
		// Convert DB message to WebSocket message
		wsMessage := s.convertDBMessageToWS(dbMsg)
		wsMessages = append(wsMessages, wsMessage)

		// Set next cursor to the last message ID
		if i == len(messages)-1 && hasMore {
			nextCursor = dbMsg.ID
		}
	}

	// Create response
	result := MessagesResult{
		Messages:   wsMessages,
		HasMore:    hasMore,
		NextCursor: nextCursor,
	}

	// Send response back to user
	response := Message{
		Type:      MessageTypeMessagesResult,
		Content:   "", // Result will be in metadata
		From:      userID,
		Timestamp: time.Now(),
		Metadata:  result,
	}

	responseID, _ := ulid.New(ulid.Now(), nil)
	response.ID = responseID

	s.SendToUserDistributed(userID, response)
	return nil
}

// HandleGetFileMessages handles requests for paginated file message history
func (s *WSServer) HandleGetFileMessages(userID ulid.ULID, request GetFileMessagesRequest) error {
	// Set default limit if not provided
	if request.Limit <= 0 {
		request.Limit = DefaultMessagePageSize
	}

	// Verify user has access to the chat
	participants, err := s.Deps.Store.GetChatParticipants(context.Background(), request.ChatID)
	if err != nil {
		log.Printf("Failed to get chat participants: %v", err)
		return err
	}

	// Check if user is a participant
	userIsParticipant := false
	for _, participant := range participants {
		if participant.UserID == userID.String() {
			userIsParticipant = true
			break
		}
	}

	if !userIsParticipant {
		log.Printf("User %s is not a participant in chat %s", userID, request.ChatID)
		return err
	}

	// Get file messages from database
	messages, err := s.Deps.Store.GetFileMessages(context.Background(), db.GetFileMessagesParams{
		ChatID: request.ChatID,
		Cursor: request.Cursor,
		Limit:  request.Limit + 1, // Request one extra to check if there are more
	})
	if err != nil {
		log.Printf("Failed to get file messages: %v", err)
		return err
	}

	// Convert and process similar to HandleGetMessages
	var wsMessages []Message
	hasMore := false
	nextCursor := ""

	if int32(len(messages)) > request.Limit {
		hasMore = true
		messages = messages[:request.Limit]
	}

	for i, dbMsg := range messages {
		wsMessage := s.convertDBMessageToWS(dbMsg)
		wsMessages = append(wsMessages, wsMessage)

		if i == len(messages)-1 && hasMore {
			nextCursor = dbMsg.ID
		}
	}

	// Create response
	result := MessagesResult{
		Messages:   wsMessages,
		HasMore:    hasMore,
		NextCursor: nextCursor,
	}

	// Send response back to user
	response := Message{
		Type:      MessageTypeMessagesResult,
		Content:   "",
		From:      userID,
		Timestamp: time.Now(),
		Metadata:  result,
	}

	responseID, _ := ulid.New(ulid.Now(), nil)
	response.ID = responseID

	s.SendToUserDistributed(userID, response)
	return nil
}

// convertDBMessageToWS converts a database message to a WebSocket message
func (s *WSServer) convertDBMessageToWS(dbMsg interface{}) Message {
	// Handle different DB message types that might be represented
	switch msg := dbMsg.(type) {
	case db.GetChatMessagesRow:
		return s.convertGetChatMessagesRowToWS(msg)
	case db.GetFileMessagesRow:
		return s.convertGetFileMessagesRowToWS(msg)
	case db.GetUndeliveredMessagesRow:
		return s.convertGetUndeliveredMessagesRowToWS(msg)
	default:
		log.Printf("Unknown DB message type: %T", dbMsg)
		return Message{}
	}
}

// convertGetChatMessagesRowToWS converts GetChatMessagesRow to WebSocket Message
func (s *WSServer) convertGetChatMessagesRowToWS(dbMsg db.GetChatMessagesRow) Message {
	senderID, _ := ulid.Parse(dbMsg.SenderID)
	messageID, _ := ulid.Parse(dbMsg.ID)

	var msgType MessageType
	switch dbMsg.MessageType {
	case db.MTypeText:
		msgType = MessageTypeChat
	case db.MTypeFile, db.MTypeImage, db.MTypeVideo, db.MTypeAudio:
		msgType = MessageTypeFile
	default:
		msgType = MessageTypeChat
	}

	wsMessage := Message{
		ID:        messageID,
		Type:      msgType,
		ChatType:  ChatTypePersonal, // This would need to be determined from chat type
		Content:   dbMsg.Content.String,
		From:      senderID,
		Timestamp: dbMsg.CreatedAt,
	}

	// Handle file data if it exists
	if dbMsg.FileData != nil {
		var fileData map[string]interface{}
		if err := json.Unmarshal(dbMsg.FileData, &fileData); err == nil {
			wsMessage.File = &FileAttachment{
				FileUrl:  fileData["fileUrl"].(string),
				FileName: fileData["name"].(string),
				FileSize: int64(fileData["size"].(float64)),
				MimeType: fileData["mimeType"].(string),
			}
		}
	}

	// Enrich message with sender information
	s.enrichMessageWithSenderInfo(&wsMessage)

	return wsMessage
}

// convertGetFileMessagesRowToWS converts GetFileMessagesRow to WebSocket Message
func (s *WSServer) convertGetFileMessagesRowToWS(dbMsg db.GetFileMessagesRow) Message {
	senderID, _ := ulid.Parse(dbMsg.SenderID)
	messageID, _ := ulid.Parse(dbMsg.ID)

	wsMessage := Message{
		ID:        messageID,
		Type:      MessageTypeFile,
		ChatType:  ChatTypePersonal,
		Content:   dbMsg.Content.String,
		From:      senderID,
		Timestamp: dbMsg.CreatedAt,
	}

	// Handle file data
	if dbMsg.FileData != nil {
		var fileData map[string]interface{}
		if err := json.Unmarshal(dbMsg.FileData, &fileData); err == nil {
			wsMessage.File = &FileAttachment{
				FileUrl:  fileData["fileUrl"].(string),
				FileName: fileData["name"].(string),
				FileSize: int64(fileData["size"].(float64)),
				MimeType: fileData["mimeType"].(string),
			}
		}
	}

	// Enrich message with sender information
	s.enrichMessageWithSenderInfo(&wsMessage)

	return wsMessage
}

// convertGetUndeliveredMessagesRowToWS converts GetUndeliveredMessagesRow to WebSocket Message
func (s *WSServer) convertGetUndeliveredMessagesRowToWS(dbMsg db.GetUndeliveredMessagesRow) Message {
	senderID, _ := ulid.Parse(dbMsg.SenderID)
	messageID, _ := ulid.Parse(dbMsg.ID)

	var msgType MessageType
	switch dbMsg.MessageType {
	case db.MTypeText:
		msgType = MessageTypeChat
	case db.MTypeFile, db.MTypeImage, db.MTypeVideo, db.MTypeAudio:
		msgType = MessageTypeFile
	default:
		msgType = MessageTypeChat
	}

	wsMessage := Message{
		ID:        messageID,
		Type:      msgType,
		ChatType:  ChatTypePersonal,
		Content:   dbMsg.Content.String,
		From:      senderID,
		Timestamp: dbMsg.CreatedAt,
	}

	// Handle file data if it exists
	if dbMsg.FileData != nil {
		var fileData map[string]interface{}
		if err := json.Unmarshal(dbMsg.FileData, &fileData); err == nil {
			wsMessage.File = &FileAttachment{
				FileUrl:  fileData["fileUrl"].(string),
				FileName: fileData["name"].(string),
				FileSize: int64(fileData["size"].(float64)),
				MimeType: fileData["mimeType"].(string),
			}
		}
	}

	// Enrich message with sender information
	s.enrichMessageWithSenderInfo(&wsMessage)

	return wsMessage
}

// BatchedReadReceiptProcessor handles read receipts in batches for better performance
type BatchedReadReceiptProcessor struct {
	deps        *deps.Dependencies
	batchBuffer []ReadReceiptBatch
	ticker      *time.Ticker
	mu          sync.Mutex
}

type ReadReceiptBatch struct {
	UserID        string
	ChatID        string
	LastMessageID string
	Timestamp     time.Time
}

// NewBatchedReadReceiptProcessor creates a new batched processor
func NewBatchedReadReceiptProcessor(deps *deps.Dependencies) *BatchedReadReceiptProcessor {
	processor := &BatchedReadReceiptProcessor{
		deps:        deps,
		batchBuffer: make([]ReadReceiptBatch, 0, 100),
		ticker:      time.NewTicker(200 * time.Millisecond), // Process every 200ms
	}

	// Start background processing
	go processor.processBatches()

	return processor
}

// AddReadReceipt adds a read receipt to the batch
func (p *BatchedReadReceiptProcessor) AddReadReceipt(userID ulid.ULID, chatID, lastMessageID string) {
	p.mu.Lock()
	defer p.mu.Unlock()

	p.batchBuffer = append(p.batchBuffer, ReadReceiptBatch{
		UserID:        userID.String(),
		ChatID:        chatID,
		LastMessageID: lastMessageID,
		Timestamp:     time.Now(),
	})

	// If batch is full, process immediately
	if len(p.batchBuffer) >= 50 {
		p.flushBatch()
	}
}

// processBatches runs in background to process batches periodically
func (p *BatchedReadReceiptProcessor) processBatches() {
	for range p.ticker.C {
		p.mu.Lock()
		if len(p.batchBuffer) > 0 {
			p.flushBatch()
		}
		p.mu.Unlock()
	}
}

// flushBatch processes the current batch using the scalable SQL function
func (p *BatchedReadReceiptProcessor) flushBatch() {
	if len(p.batchBuffer) == 0 {
		return
	}

	// Prepare batch parameters for the scalable SQL function
	userIDs := make([]string, len(p.batchBuffer))
	chatIDs := make([]string, len(p.batchBuffer))
	messageIDs := make([]string, len(p.batchBuffer))
	timestamps := make([]time.Time, len(p.batchBuffer))

	for i, batch := range p.batchBuffer {
		userIDs[i] = batch.UserID
		chatIDs[i] = batch.ChatID
		messageIDs[i] = batch.LastMessageID
		timestamps[i] = batch.Timestamp
	}

	// Use the new scalable BatchMarkMessagesAsRead function
	err := p.deps.Store.BatchMarkMessagesAsRead(context.Background(), db.BatchMarkMessagesAsReadParams{
		UserIds:          userIDs,    // user_ids
		ChatIds:          chatIDs,    // chat_ids
		LastMessageIds:   messageIDs, // last_message_ids
		ReadAtTimestamps: timestamps, // read_at timestamps
	})

	if err != nil {
		log.Printf("Failed to process read receipt batch of %d items: %v", len(p.batchBuffer), err)
	}
	//  else {
	// 	log.Printf("Successfully processed read receipt batch of %d items", len(p.batchBuffer))
	// }

	// Clear the buffer
	p.batchBuffer = p.batchBuffer[:0]
}

// Stop stops the batch processor
func (p *BatchedReadReceiptProcessor) Stop() {
	p.ticker.Stop()
	p.mu.Lock()
	defer p.mu.Unlock()
	// Process any remaining items
	p.flushBatch()
}

// getUsersWithActiveChats returns all user IDs who have active chats with the given user
func (s *WSServer) getUsersWithActiveChats(userID ulid.ULID) []ulid.ULID {
	// Get all active chats for this user
	chats, err := s.Deps.Store.GetUserActiveChats(context.Background(), userID.String())
	if err != nil {
		log.Printf("Failed to get user active chats for %s: %v", userID, err)
		return []ulid.ULID{}
	}

	var relatedUserIDs []ulid.ULID

	// For each chat, get all participants (excluding the user themselves)
	for _, chat := range chats {
		participantIDs, err := s.Deps.Store.GetChatParticipantIDs(context.Background(), chat.ID)
		if err != nil {
			log.Printf("Failed to get chat participants for chat %s: %v", chat.ID, err)
			continue
		}

		// Add all participants except the user themselves
		for _, participantIDStr := range participantIDs {
			participantID, err := ulid.Parse(participantIDStr)
			if err != nil {
				log.Printf("Failed to parse participant ID %s: %v", participantIDStr, err)
				continue
			}

			if participantID != userID {
				// Check if we already have this user to avoid duplicates
				exists := false
				for _, existingID := range relatedUserIDs {
					if existingID == participantID {
						exists = true
						break
					}
				}
				if !exists {
					relatedUserIDs = append(relatedUserIDs, participantID)
				}
			}
		}
	}

	return relatedUserIDs
}

// getSenderInfo fetches sender information for display in messages
func (s *WSServer) getSenderInfo(senderID ulid.ULID) *SenderInfo {
	// Get user by ID from database
	user, err := s.Deps.Store.GetUserByIdOrEmailorFullPhoneNumber(context.Background(), db.GetUserByIdOrEmailorFullPhoneNumberParams{
		ID: senderID.String(),
	})
	if err != nil {
		log.Printf("Failed to get sender info for user %s: %v", senderID, err)
		return nil
	}

	// Convert to SenderInfo
	senderInfo := &SenderInfo{
		ID:       user.ID,
		Name:     helpers.PGTextToStringOrNil(user.Name),
		ImageUrl: helpers.PGTextToStringOrNil(user.ImageUrl),
	}

	return senderInfo
}

// enrichMessageWithSenderInfo adds sender information to a message
func (s *WSServer) enrichMessageWithSenderInfo(message *Message) {
	if message.SenderInfo == nil {
		message.SenderInfo = s.getSenderInfo(message.From)
	}
}
