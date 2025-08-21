package ws

import (
	"context"
	"encoding/json"
	"log"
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
	Deps *deps.Dependencies
	Hub  *Hub
}

func NewWSServer(h *Hub, deps *deps.Dependencies) *WSServer {
	server := &WSServer{
		Hub:  h,
		Deps: deps,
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

		log.Printf("Verifying token for WebSocket connection")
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

		log.Printf("WebSocket connection authenticated for user: %s", userID)

		// Create new client
		client := NewClient(userID, s.Hub, c)

		// Register client with hub
		s.Hub.register <- client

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
	// Generate message ID
	messageID, err := helpers.GenerateULID()
	if err != nil {
		log.Printf("Failed to generate message ID: %v", err)
		return err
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
		s.Hub.SendToUser(toUserID, message)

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
		log.Printf("User %s is offline, message will be delivered when they connect", toUserID)
	}

	// Always send back to sender for confirmation
	s.Hub.SendToUser(fromUserID, message)
	return nil
}

// SendPersonalFileMessage sends a file message between two users and saves to database
func (s *WSServer) SendPersonalFileMessage(fromUserID, toUserID ulid.ULID, file FileAttachment, caption string) error {
	// Generate message ID
	messageID, err := helpers.GenerateULID()
	if err != nil {
		log.Printf("Failed to generate message ID: %v", err)
		return err
	}

	// Find or create personal chat between users
	chatID, err := s.findOrCreatePersonalChat(fromUserID, toUserID)
	if err != nil {
		log.Printf("Failed to find/create personal chat: %v", err)
		return err
	}

	// Create file data JSON
	fileData := map[string]interface{}{
		"url":       file.URL,
		"name":      file.Filename,
		"size":      file.Filesize,
		"mime_type": file.MimeType,
	}
	fileDataJSON, err := json.Marshal(fileData)
	if err != nil {
		log.Printf("Failed to marshal file data: %v", err)
		return err
	}

	// Determine message type based on MIME type
	var messageType db.MType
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
		s.Hub.SendToUser(toUserID, message)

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
	}

	// Always send back to sender for confirmation
	s.Hub.SendToUser(fromUserID, message)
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

	// Send to all participants in the room
	s.Hub.SendToRoom(roomID, message)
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
		"url":       file.URL,
		"name":      file.Filename,
		"size":      file.Filesize,
		"mime_type": file.MimeType,
	}
	fileDataJSON, err := json.Marshal(fileData)
	if err != nil {
		log.Printf("Failed to marshal file data: %v", err)
		return err
	}

	// Determine message type based on MIME type
	var messageType db.MType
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

	// Send to all participants in the room
	s.Hub.SendToRoom(roomID, message)
	return nil
}

// NotifyUserOnline sends online status to all user's contacts
func (s *WSServer) NotifyUserOnline(userID ulid.ULID) {
	message := Message{
		Type:      MessageTypeUserOnline,
		From:      userID,
		Timestamp: time.Now(),
	}
	messageID, _ := ulid.New(ulid.Now(), nil)
	message.ID = messageID

	// You might want to implement a friends/contacts system
	// For now, this broadcasts to all connected clients
	s.Hub.broadcast <- message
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

	s.Hub.broadcast <- message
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

	log.Printf("Delivering %d offline messages to user %s", len(messages), userID)

	// Deliver messages in reverse order (oldest first)
	for i := len(messages) - 1; i >= 0; i-- {
		var message Message
		if err := json.Unmarshal([]byte(messages[i]), &message); err != nil {
			log.Printf("Failed to unmarshal offline message: %v", err)
			continue
		}

		// Send the offline message to the now-online user
		s.Hub.SendToUser(userID, message)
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

	log.Printf("Delivering %d undelivered messages from DB to user %s", len(messages), userID)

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
					URL:      fileData["url"].(string),
					Filename: fileData["name"].(string),
					Filesize: int64(fileData["size"].(float64)),
					MimeType: fileData["mime_type"].(string),
				}
			}
		}

		// Send the message
		s.Hub.SendToUser(userID, wsMessage)
	}

	// Mark all messages as delivered for all chats the user participates in
	// Get all user's chats first
	userChats, err := s.Deps.Store.GetUserActiveChats(context.Background(), userID.String())
	if err != nil {
		log.Printf("Failed to get user chats for marking delivered: %v", err)
		return
	}

	// Mark messages as delivered for each chat
	for _, chat := range userChats {
		err = s.Deps.Store.MarkMessagesAsDelivered(context.Background(), db.MarkMessagesAsDeliveredParams{
			UserID: userID.String(),
			ChatID: chat.ID,
		})
		if err != nil {
			log.Printf("Failed to mark messages as delivered for user %s in chat %s: %v", userID, chat.ID, err)
		}
	}
}

// HandleMarkMessagesAsRead marks messages as read when user views a chat
func (s *WSServer) HandleMarkMessagesAsRead(userID ulid.ULID, chatID string) error {
	err := s.Deps.Store.MarkMessagesAsRead(context.Background(), db.MarkMessagesAsReadParams{
		UserID: userID.String(),
		ChatID: chatID,
	})
	if err != nil {
		log.Printf("Failed to mark messages as read for user %s in chat %s: %v", userID, chatID, err)
		return err
	}

	// Notify other participants that messages have been read
	s.notifyMessageStatusUpdate(userID, chatID, "read")
	return nil
}

// notifyMessageStatusUpdate notifies other chat participants about message status changes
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
				s.Hub.SendToUser(participantID, statusMessage)
			}
		}
	}
}

// HandleTypingIndicator handles typing indicator messages
func (s *WSServer) HandleTypingIndicator(fromUserID ulid.ULID, chatID string, isTyping bool) {
	// Get chat participants
	participants, err := s.Deps.Store.GetChatParticipants(context.Background(), chatID)
	if err != nil {
		log.Printf("Failed to get chat participants for typing indicator: %v", err)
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
		Timestamp: time.Now(),
	}
	typingMsgID, _ := ulid.New(ulid.Now(), nil)
	typingMessage.ID = typingMsgID

	// Send to all other participants
	for _, participant := range participants {
		if participant.UserID != fromUserID.String() {
			participantID, err := ulid.Parse(participant.UserID)
			if err == nil {
				s.Hub.SendToUser(participantID, typingMessage)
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

	s.Hub.SendToUser(userID, response)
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

	s.Hub.SendToUser(userID, response)
	return nil
}

// convertDBMessageToWS converts a database message to a WebSocket message
func (s *WSServer) convertDBMessageToWS(dbMsg interface{}) Message {
	// Handle different DB message types that might be returned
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
				URL:      fileData["url"].(string),
				Filename: fileData["name"].(string),
				Filesize: int64(fileData["size"].(float64)),
				MimeType: fileData["mime_type"].(string),
			}
		}
	}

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
				URL:      fileData["url"].(string),
				Filename: fileData["name"].(string),
				Filesize: int64(fileData["size"].(float64)),
				MimeType: fileData["mime_type"].(string),
			}
		}
	}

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
				URL:      fileData["url"].(string),
				Filename: fileData["name"].(string),
				Filesize: int64(fileData["size"].(float64)),
				MimeType: fileData["mime_type"].(string),
			}
		}
	}

	return wsMessage
}
