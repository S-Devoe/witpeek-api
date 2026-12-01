package ws

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"slices"
	"sync"
	"time"

	"github.com/gofiber/contrib/v3/websocket"
	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/oklog/ulid/v2"
	"github.com/witpeek/helpers"
	redisx "github.com/witpeek/infra/redis"
	db "github.com/witpeek/internal/db/sqlc"
	"github.com/witpeek/internal/deps"
	"github.com/witpeek/internal/notifications"
)

type WSServer struct {
	Deps                 *deps.Dependencies
	Hub                  HubInterface
	ServerID             string // Unique server ID to prevent RabbitMQ echo
	NotificationEnqueuer *notifications.NotificationEnqueuer

	// senderInfoCache holds recently looked-up sender names/avatars
	// (userID -> cachedSenderInfo) so busy chats don't re-query the same user
	// for every message, typing event and read receipt.
	senderInfoCache sync.Map
}

type cachedSenderInfo struct {
	info    *SenderInfo
	expires time.Time
}

const senderInfoCacheTTL = time.Minute

func NewWSServer(h HubInterface, deps *deps.Dependencies) *WSServer {
	// Generate unique server ID
	serverID, _ := helpers.GenerateULID()

	server := &WSServer{
		Hub:                  h,
		Deps:                 deps,
		ServerID:             serverID.String(),
		NotificationEnqueuer: notifications.NewNotificationEnqueuer(deps),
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
			c.WriteMessage(websocket.TextMessage, []byte(`{"error":"Invalid or expired token","code":"INVALID_TOKEN"}`))
			return
		}

		if s.Deps.RedisClient != nil && redisx.IsUserDeleted(context.Background(), s.Deps.RedisClient.Client, payload.Sub) {
			c.WriteMessage(websocket.TextMessage, []byte(`{"error":"Invalid or expired token","code":"INVALID_TOKEN"}`))
			return
		}

		userID, err := ulid.Parse(payload.Sub)
		if err != nil {
			log.Printf("Invalid user ID format: %v", err)
			c.WriteMessage(websocket.TextMessage, []byte(`{"error":"Invalid user ID format","code":"INVALID_USER_ID"}`))
			return
		}

		// Create new client
		client := NewClient(userID, s.Hub, c)

		if !s.Hub.RegisterClient(client) {
			c.WriteMessage(websocket.TextMessage, []byte(`{"error":"Too many connections","code":"CONNECTION_LIMIT"}`))
			return
		}

		// Notify that user is online
		s.NotifyUserOnline(userID)

		// Start the writer before sending the backlog so it drains the send
		// buffer; the backlog is delivered in the background, paced to the
		// buffer, while the reader runs.
		go client.writePump()
		go s.deliverUndeliveredMessagesFromDB(client)
		client.readPump(s.Hub) // This blocks until connection closes

		// Notify that user is offline when connection closes
		s.NotifyUserOffline(userID)
	})
}

// SendPersonalMessage sends a direct message between two users and saves to database
func (s *WSServer) SendPersonalMessage(chatID, fromUserID, toUserID ulid.ULID, content string) error {
	return s.SendPersonalMessageWithID(ulid.ULID{}, chatID, fromUserID, toUserID, content)
}

// SendPersonalMessageWithID sends a direct message with a specific ID (for WebSocket messages)
func (s *WSServer) SendPersonalMessageWithID(messageID ulid.ULID, chatID, fromUserID, toUserID ulid.ULID, content string) error {

	// Generate message ID if not provided
	if messageID.String() == "00000000000000000000000000" {
		var err error
		messageID, err = helpers.GenerateULID()
		if err != nil {
			log.Printf("Failed to generate message ID: %v", err)
			return err
		}
	}

	if err := s.authorizePersonalMessage(chatID, fromUserID, toUserID); err != nil {
		return err
	}

	// Save message to database
	dbMessage, err := s.saveMessageToDB(db.CreateMessageParams{
		ID:          messageID.String(),
		ChatID:      chatID.String(),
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
		ChatID:    chatID,
	}

	// Check if recipient is online
	isRecipientOnline := s.Hub.IsUserOnline(toUserID)

	if isRecipientOnline {
		// User is online, send via WebSocket
		s.SendToUserDistributed(toUserID, message)

		// Check if user is actively viewing this chat
		isActivelyViewing := s.Hub.IsUserActivelyViewingChat(toUserID, chatID.String())

		if isActivelyViewing {
			// Auto-mark as read since user is viewing the chat
			s.markMessageAsRead(dbMessage.ID, toUserID.String())
		} else {
			// Mark as delivered only
			s.markMessageAsDelivered(dbMessage.ID, toUserID.String())
			// User is online but not viewing this chat - send push notification
			s.sendChatPushNotification(fromUserID.String(), toUserID.String(), content, chatID.String())
		}
	} else {
		// User is offline, they'll get it when they come online
		// Create message_status entry with 'sent' state so GetUndeliveredMessages finds it
		err := s.markMessageAsSent(dbMessage.ID, toUserID.String())
		if err != nil {
			log.Printf("Failed to mark message as sent for offline user %s: %v", toUserID, err)
		}
		// Send push notification to offline user
		s.sendChatPushNotification(fromUserID.String(), toUserID.String(), content, chatID.String())
	}

	return nil
}

// SendPersonalFileMessage sends a file message between two users and saves to database
func (s *WSServer) SendPersonalFileMessage(chatID, fromUserID, toUserID ulid.ULID, file FileAttachment, caption string) error {
	return s.SendPersonalFileMessageWithID(ulid.ULID{}, chatID, fromUserID, toUserID, file, caption)
}

// SendPersonalFileMessageWithID sends a file message with a specific ID (for WebSocket messages)
func (s *WSServer) SendPersonalFileMessageWithID(messageID ulid.ULID, chatID ulid.ULID, fromUserID, toUserID ulid.ULID, file FileAttachment, caption string) error {
	// Generate message ID if not provided
	if messageID.String() == "00000000000000000000000000" {
		var err error
		messageID, err = helpers.GenerateULID()
		if err != nil {
			log.Printf("Failed to generate message ID: %v", err)
			return err
		}
	}

	if err := s.authorizePersonalMessage(chatID, fromUserID, toUserID); err != nil {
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
		ChatID:      chatID.String(),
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
		ChatID:    chatID,
	}

	// Check if recipient is online
	isRecipientOnline := s.Hub.IsUserOnline(toUserID)

	if isRecipientOnline {
		// User is online, send via WebSocket
		s.SendToUserDistributed(toUserID, message)

		// Check if user is actively viewing this chat
		isActivelyViewing := s.Hub.IsUserActivelyViewingChat(toUserID, chatID.String())

		if isActivelyViewing {
			// Auto-mark as read since user is viewing the chat
			s.markMessageAsRead(dbMessage.ID, toUserID.String())
		} else {
			// Mark as delivered only
			s.markMessageAsDelivered(dbMessage.ID, toUserID.String())
			// User is online but not viewing this chat - send push notification
			notificationContent := s.getFileNotificationMessage(file.MimeType, caption)
			s.sendChatPushNotification(fromUserID.String(), toUserID.String(), notificationContent, chatID.String())
		}
	} else {
		// User is offline, they'll get it when they come online
		log.Printf("User %s is offline, file message will be delivered when they connect", toUserID)
		// Create message_status entry with 'sent' state so GetUndeliveredMessages finds it
		err := s.markMessageAsSent(dbMessage.ID, toUserID.String())
		if err != nil {
			log.Printf("Failed to mark file message as sent for offline user %s: %v", toUserID, err)
		}
		// Send push notification to offline user
		notificationContent := s.getFileNotificationMessage(file.MimeType, caption)
		s.sendChatPushNotification(fromUserID.String(), toUserID.String(), notificationContent, chatID.String())
	}

	// Don't send back to sender - they already have it locally
	return nil
}

// SendGroupMessage sends a message to a group chat room and saves to database
func (s *WSServer) SendGroupMessage(fromUserID, chatID ulid.ULID, content string) error {
	// Generate message ID
	messageID, err := helpers.GenerateULID()
	if err != nil {
		log.Printf("Failed to generate message ID: %v", err)
		return err
	}

	participants, err := s.groupParticipantsForSender(chatID, fromUserID)
	if err != nil {
		return err
	}

	// Save message to database
	dbMessage, err := s.saveMessageToDB(db.CreateMessageParams{
		ID:          messageID.String(),
		ChatID:      chatID.String(),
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
		ChatID:    chatID,
		Timestamp: dbMessage.CreatedAt,
	}

	// Look up the sender once rather than once per recipient.
	s.enrichMessageWithSenderInfo(&message)

	usersNeedingPushNotification := s.fanOutGroupMessage(message, dbMessage.ID, fromUserID, chatID, participants)

	// Send push notifications to users who are offline or not viewing the chat
	if len(usersNeedingPushNotification) > 0 {
		s.sendGroupChatPushNotifications(fromUserID.String(), usersNeedingPushNotification, content, chatID.String())
	}

	return nil
}

// SendGroupFileMessage sends a file message to a group chat room and saves to database
func (s *WSServer) SendGroupFileMessage(fromUserID, chatID ulid.ULID, file FileAttachment, caption string) error {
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

	participants, err := s.groupParticipantsForSender(chatID, fromUserID)
	if err != nil {
		return err
	}

	// Save message to database
	dbMessage, err := s.saveMessageToDB(db.CreateMessageParams{
		ID:          messageID.String(),
		ChatID:      chatID.String(),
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
		ChatID:    chatID,
		Timestamp: dbMessage.CreatedAt,
	}

	// Look up the sender once rather than once per recipient.
	s.enrichMessageWithSenderInfo(&message)

	usersNeedingPushNotification := s.fanOutGroupMessage(message, dbMessage.ID, fromUserID, chatID, participants)

	// Send push notifications to users who are offline or not viewing the chat
	if len(usersNeedingPushNotification) > 0 {
		notificationContent := s.getFileNotificationMessage(file.MimeType, caption)
		s.sendGroupChatPushNotifications(fromUserID.String(), usersNeedingPushNotification, notificationContent, chatID.String())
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

	s.enrichMessageWithSenderInfo(&message)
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

	s.enrichMessageWithSenderInfo(&message)
	relatedUsers := s.getUsersWithActiveChats(userID)

	// Send status update only to users with existing relationships
	for _, relatedUserID := range relatedUsers {
		s.SendToUserDistributed(relatedUserID, message)
	}
}

// Database Helper Functions

// FindOrCreatePersonalChat - public method for REST API access
func (s *WSServer) FindOrCreatePersonalChat(user1ID, user2ID ulid.ULID) (string, error) {
	return s.findOrCreatePersonalChat(user1ID, user2ID)
}

// findOrCreatePersonalChat returns the personal chat between two users,
// creating it if needed. Creation is a single transaction keyed on the user
// pair (chats.personal_key is unique), so concurrent requests from either side
// end up with the same chat, and a failure never leaves a half-created chat.
func (s *WSServer) findOrCreatePersonalChat(user1ID, user2ID ulid.ULID) (string, error) {
	if user1ID == user2ID {
		return "", errors.New("cannot start a personal chat with yourself")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	chat, err := s.Deps.Store.GetPersonalChatBetweenUsers(ctx, db.GetPersonalChatBetweenUsersParams{
		UserID:   user1ID.String(),
		UserID_2: user2ID.String(),
	})
	if err == nil {
		return chat.ID, nil
	}
	if !errors.Is(err, db.ErrRecordNotFound) {
		return "", err
	}

	a, b := user1ID.String(), user2ID.String()
	if a > b {
		a, b = b, a
	}
	key := a + ":" + b

	newID, err := helpers.GenerateULID()
	if err != nil {
		return "", err
	}

	var chatID string
	err = s.Deps.Store.ExecTx(ctx, func(q *db.Queries) error {
		id, err := q.InsertPersonalChatIfAbsent(ctx, db.InsertPersonalChatIfAbsentParams{
			ID:          newID.String(),
			PersonalKey: key,
		})
		if errors.Is(err, db.ErrRecordNotFound) {
			// Another request created it first (it has committed by now:
			// the insert waited on its row lock).
			chatID, err = q.GetPersonalChatIDByKey(ctx, key)
			return err
		}
		if err != nil {
			return err
		}
		chatID = id
		for _, uid := range []string{user1ID.String(), user2ID.String()} {
			if _, err := q.AddChatParticipant(ctx, db.AddChatParticipantParams{
				ChatID: id,
				UserID: uid,
				Role:   "member",
			}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	return chatID, nil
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

// markMessageAsRead marks a message as read for a specific user
func (s *WSServer) markMessageAsRead(messageID, userID string) error {
	_, err := s.Deps.Store.CreateMessageStatus(context.Background(), db.CreateMessageStatusParams{
		MessageID: messageID,
		UserID:    userID,
		State:     db.MessageStateRead,
	})
	return err
}

const (
	// offlinePageSize stays well under the client's 256-message send buffer.
	offlinePageSize = 100
	// offlineDrainTimeout bounds how long we wait for a slow client to drain
	// its buffer before giving up (the rest is delivered on next connect).
	offlineDrainTimeout = 15 * time.Second
)

// deliverUndeliveredMessagesFromDB sends the messages a user missed while
// offline. It pages through the backlog, waits for the client's send buffer to
// drain between pages (so a large backlog can't overflow it and drop the
// connection), and marks exactly the messages it sent as delivered — so a
// message arriving mid-delivery is never marked delivered without being sent.
func (s *WSServer) deliverUndeliveredMessagesFromDB(client *Client) {
	userID := client.UserID
	afterID := ""
	for {
		if !waitForSendBuffer(client, offlinePageSize) {
			return // client went away or is too slow; retry on next connect
		}

		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		messages, err := s.Deps.Store.GetUndeliveredMessagesPage(ctx, db.GetUndeliveredMessagesPageParams{
			UserID:   userID.String(),
			AfterID:  afterID,
			PageSize: offlinePageSize,
		})
		cancel()
		if err != nil {
			log.Printf("Failed to get undelivered messages for user %s: %v", userID, err)
			return
		}
		if len(messages) == 0 {
			return
		}

		sent := make([]string, 0, len(messages))
		for _, dbMsg := range messages {
			afterID = dbMsg.ID
			senderID, err := ulid.Parse(dbMsg.SenderID)
			if err != nil {
				log.Printf("Invalid sender ID: %v", err)
				continue
			}
			msgType := MessageTypeChat
			switch dbMsg.MessageType {
			case db.MTypeFile, db.MTypeImage, db.MTypeVideo, db.MTypeAudio:
				msgType = MessageTypeFile
			}
			wsMessage := Message{
				ID:        parseULID(dbMsg.ID),
				Type:      msgType,
				ChatType:  ChatTypePersonal,
				Content:   dbMsg.Content.String,
				From:      senderID,
				To:        &userID,
				Timestamp: dbMsg.CreatedAt,
				ChatID:    parseULID(dbMsg.ChatID),
				File:      parseFileData(dbMsg.FileData),
				// Sender details come from the query's users join; no extra lookup.
				SenderInfo: senderInfoFromRow(dbMsg.SenderID, dbMsg.SenderName, dbMsg.SenderImageUrl),
			}
			// Local delivery only: this connection lives on this node.
			s.Hub.SendToUser(userID, wsMessage)
			sent = append(sent, dbMsg.ID)
		}

		if len(sent) > 0 {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			err := s.Deps.Store.MarkMessagesDeliveredByIDs(ctx, db.MarkMessagesDeliveredByIDsParams{
				MessageIds: sent,
				UserID:     userID.String(),
			})
			cancel()
			if err != nil {
				log.Printf("Failed to mark messages as delivered for user %s: %v", userID, err)
				return
			}
		}
		if len(messages) < offlinePageSize {
			return
		}
	}
}

// waitForSendBuffer waits until the client's send buffer has room for n more
// messages. It returns false if the client disconnects or the wait times out.
func waitForSendBuffer(client *Client, n int) bool {
	deadline := time.Now().Add(offlineDrainTimeout)
	for cap(client.send)-len(client.send) < n {
		if time.Now().After(deadline) {
			return false
		}
		select {
		case <-client.done:
			return false
		case <-time.After(50 * time.Millisecond):
		}
	}
	select {
	case <-client.done:
		return false
	default:
		return true
	}
}

// notifyMessageStatusUpdate notifies other chat participants about message status changes
func (s *WSServer) notifyMessageStatusUpdate(userID ulid.ULID, chatID, status string) {
	// chatID comes straight from the client, so it must not be trusted.
	chatULID, err := ulid.Parse(chatID)
	if err != nil {
		return
	}

	participants, err := s.Deps.Store.GetChatParticipants(context.Background(), chatID)
	if err != nil {
		log.Printf("Failed to get chat participants for status update: %v", err)
		return
	}
	if !slices.ContainsFunc(participants, func(p db.GetChatParticipantsRow) bool { return p.UserID == userID.String() }) {
		return
	}

	statusMessage := Message{
		Type:      MessageTypeStatusUpdate,
		From:      userID,
		Content:   status,
		Timestamp: time.Now(),
		ChatID:    chatULID,
	}
	statusMsgID, _ := ulid.New(ulid.Now(), nil)
	statusMessage.ID = statusMsgID
	s.enrichMessageWithSenderInfo(&statusMessage)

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

// notifyReadStatusBatch tells the other participants of each chat that the
// reader has read it. It loads the participants of every chat in the batch
// with a single query instead of one query per (reader, chat).
func (s *WSServer) notifyReadStatusBatch(readersByChat map[string][]ulid.ULID) {
	if len(readersByChat) == 0 {
		return
	}
	chatIDs := make([]string, 0, len(readersByChat))
	for chatID := range readersByChat {
		if _, err := ulid.Parse(chatID); err == nil { // chatID comes from the client
			chatIDs = append(chatIDs, chatID)
		}
	}
	if len(chatIDs) == 0 {
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	rows, err := s.Deps.Store.GetActiveParticipantsForChats(ctx, chatIDs)
	if err != nil {
		log.Printf("Failed to get chat participants for read status batch: %v", err)
		return
	}
	participants := make(map[string][]string, len(chatIDs))
	for _, r := range rows {
		participants[r.ChatID] = append(participants[r.ChatID], r.UserID)
	}

	for _, chatID := range chatIDs {
		members := participants[chatID]
		chatULID := ulid.MustParse(chatID)
		for _, reader := range readersByChat[chatID] {
			if !slices.Contains(members, reader.String()) {
				continue // only participants can mark a chat read
			}
			statusMessage := Message{
				Type:      MessageTypeStatusUpdate,
				From:      reader,
				Content:   "read",
				Timestamp: time.Now(),
				ChatID:    chatULID,
			}
			statusMessage.ID, _ = ulid.New(ulid.Now(), nil)
			s.enrichMessageWithSenderInfo(&statusMessage) // cached per user
			for _, member := range members {
				if member == reader.String() {
					continue
				}
				if memberID, err := ulid.Parse(member); err == nil {
					s.SendToUserDistributed(memberID, statusMessage)
				}
			}
		}
	}
}

// HandleTypingIndicator handles typing indicator messages. One query: the
// chat's active participants. The sender must be one of them.
func (s *WSServer) HandleTypingIndicator(fromUserID ulid.ULID, chatID ulid.ULID, isTyping bool) {
	participants, err := s.Deps.Store.GetChatParticipants(context.Background(), chatID.String())
	if err != nil {
		log.Printf("Failed to get chat participants for typing indicator: %v", err)
		return
	}
	if len(participants) == 0 {
		// No such chat: legacy clients send the other user's ID as chatID
		// for a personal chat that doesn't exist yet.
		s.handlePersonalChatTypingIndicator(fromUserID, chatID, isTyping)
		return
	}
	if !slices.ContainsFunc(participants, func(p db.GetChatParticipantsRow) bool { return p.UserID == fromUserID.String() }) {
		return
	}
	s.sendTypingIndicatorToParticipants(fromUserID, chatID, isTyping, participants)
}

// handlePersonalChatTypingIndicator handles typing indicators for personal chats where chatID might be the other user's ID
func (s *WSServer) handlePersonalChatTypingIndicator(fromUserID ulid.ULID, chatID ulid.ULID, isTyping bool) {
	// Try to parse chatID as a user ID (common pattern for personal chats)
	// toUserID, err := ulid.Parse(chatID)
	// if err != nil {
	// 	log.Printf("ChatID %s is not a valid user ID for personal chat typing indicator", chatID)
	// 	return
	// }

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
		ChatID:    chatID,
		Timestamp: time.Now(),
	}
	typingMsgID, _ := ulid.New(ulid.Now(), nil)
	typingMessage.ID = typingMsgID

	s.SendToUserDistributed(chatID, typingMessage)
}

// sendTypingIndicatorToParticipants sends typing indicator to all participants except sender
func (s *WSServer) sendTypingIndicatorToParticipants(fromUserID, chatID ulid.ULID, isTyping bool, participants []db.GetChatParticipantsRow) {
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
		ChatID:    chatID,
		Timestamp: time.Now(),
	}
	typingMsgID, _ := ulid.New(ulid.Now(), nil)
	typingMessage.ID = typingMsgID
	s.enrichMessageWithSenderInfo(&typingMessage)

	// Send to all other participants
	for _, participant := range participants {
		if participant.UserID != fromUserID.String() {
			participantID, err := ulid.Parse(participant.UserID)
			if err == nil {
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
		ChatID:    parseULID(dbMsg.ChatID),
	}

	// Handle file data if it exists
	wsMessage.File = parseFileData(dbMsg.FileData)

	// Sender details come from the query's users join; no extra lookup.
	wsMessage.SenderInfo = senderInfoFromRow(dbMsg.SenderID, dbMsg.SenderName, dbMsg.SenderImageUrl)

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
		ChatID:    parseULID(dbMsg.ChatID),
	}

	// Handle file data
	wsMessage.File = parseFileData(dbMsg.FileData)

	// Sender details come from the query's users join; no extra lookup.
	wsMessage.SenderInfo = senderInfoFromRow(dbMsg.SenderID, dbMsg.SenderName, dbMsg.SenderImageUrl)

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
		ChatID:    parseULID(dbMsg.ChatID),
	}

	// Handle file data if it exists
	wsMessage.File = parseFileData(dbMsg.FileData)

	// Sender details come from the query's users join; no extra lookup.
	wsMessage.SenderInfo = senderInfoFromRow(dbMsg.SenderID, dbMsg.SenderName, dbMsg.SenderImageUrl)

	return wsMessage
}

// getUsersWithActiveChats returns all user IDs who share an active chat with the given user
func (s *WSServer) getUsersWithActiveChats(userID ulid.ULID) []ulid.ULID {
	partnerIDs, err := s.Deps.Store.GetChatPartnerIDs(context.Background(), userID.String())
	if err != nil {
		log.Printf("Failed to get chat partners for %s: %v", userID, err)
		return nil
	}

	relatedUserIDs := make([]ulid.ULID, 0, len(partnerIDs))
	for _, id := range partnerIDs {
		partnerID, err := ulid.Parse(id)
		if err != nil {
			log.Printf("Failed to parse participant ID %s: %v", id, err)
			continue
		}
		relatedUserIDs = append(relatedUserIDs, partnerID)
	}
	return relatedUserIDs
}

// getSenderInfo fetches sender information for display in messages
func (s *WSServer) getSenderInfo(senderID ulid.ULID) *SenderInfo {
	key := senderID.String()
	if v, ok := s.senderInfoCache.Load(key); ok {
		if c := v.(cachedSenderInfo); time.Now().Before(c.expires) {
			return c.info
		}
	}
	info := s.loadSenderInfo(senderID)
	if info != nil {
		s.senderInfoCache.Store(key, cachedSenderInfo{info: info, expires: time.Now().Add(senderInfoCacheTTL)})
	}
	return info
}

// loadSenderInfo reads sender information from the database.
func (s *WSServer) loadSenderInfo(senderID ulid.ULID) *SenderInfo {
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

// sendChatPushNotification sends a push notification for a chat message via RabbitMQ
// This is async and won't block the message sending flow
func (s *WSServer) sendChatPushNotification(senderID, recipientID, content, chatID string) {
	// Get sender name for notification
	senderName := s.getSenderDisplayName(senderID)

	// Enqueue the notification via RabbitMQ for async processing
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		if s.NotificationEnqueuer == nil {
			log.Printf("NotificationEnqueuer is nil, cannot send push notification")
			return
		}

		err := s.NotificationEnqueuer.EnqueueChatNotification(ctx, recipientID, senderName, senderID, content, chatID)
		if err != nil {
			log.Printf("Failed to enqueue chat push notification: %v", err)
			return
		}

		log.Printf("Chat push notification enqueued for user %s from %s", recipientID, senderName)
	}()
}

// getSenderDisplayName gets the display name for a sender
func (s *WSServer) getSenderDisplayName(senderID string) string {
	user, err := s.Deps.Store.GetUserByID(context.Background(), senderID)
	if err != nil {
		log.Printf("Failed to get user info for sender %s: %v", senderID, err)
		return "Someone"
	}

	// Try to get the name, fallback to username
	if user.Name.Valid && user.Name.String != "" {
		return user.Name.String
	}
	if user.Username.Valid && user.Username.String != "" {
		return user.Username.String
	}
	if user.FirstName.Valid && user.FirstName.String != "" {
		if user.LastName.Valid && user.LastName.String != "" {
			return user.FirstName.String + " " + user.LastName.String
		}
		return user.FirstName.String
	}

	return "Someone"
}

// getFileNotificationMessage generates an appropriate notification message for file messages
func (s *WSServer) getFileNotificationMessage(mimeType, caption string) string {
	// If there's a caption, use it
	if caption != "" {
		return caption
	}

	// Generate message based on file type
	if mimeType == "" {
		return "Sent you a file"
	}

	if len(mimeType) >= 5 {
		switch {
		case mimeType[:5] == "image":
			return "📷 Sent you a photo"
		case mimeType[:5] == "video":
			return "🎬 Sent you a video"
		case mimeType[:5] == "audio":
			return "🎵 Sent you an audio message"
		}
	}

	return "📎 Sent you a file"
}

// sendGroupChatPushNotifications sends push notifications to multiple users for a group chat message
// This is async and won't block the message sending flow
func (s *WSServer) sendGroupChatPushNotifications(senderID string, recipientIDs []string, content, chatID string) {
	if len(recipientIDs) == 0 {
		return
	}

	// Get sender name for notification
	senderName := s.getSenderDisplayName(senderID)

	// Enqueue notifications for each recipient via RabbitMQ for async processing
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()

		if s.NotificationEnqueuer == nil {
			log.Printf("NotificationEnqueuer is nil, cannot send group push notifications")
			return
		}

		for _, recipientID := range recipientIDs {
			err := s.NotificationEnqueuer.EnqueueChatNotification(ctx, recipientID, senderName, senderID, content, chatID)
			if err != nil {
				log.Printf("Failed to enqueue group chat push notification for user %s: %v", recipientID, err)
				continue
			}
		}

		log.Printf("Group chat push notifications enqueued for %d users from %s", len(recipientIDs), senderName)
	}()
}

var errNotChatParticipant = errors.New("you are not a participant in this chat")

// authorizePersonalMessage checks that both the sender and the recipient
// belong to the chat, so a client cannot post into (or deliver to) chats it is
// not part of by supplying arbitrary IDs.
func (s *WSServer) authorizePersonalMessage(chatID, fromUserID, toUserID ulid.ULID) error {
	participantIDs, err := s.Deps.Store.GetChatParticipantIDs(context.Background(), chatID.String())
	if err != nil {
		return err
	}
	if !slices.Contains(participantIDs, fromUserID.String()) || !slices.Contains(participantIDs, toUserID.String()) {
		return errNotChatParticipant
	}
	return nil
}

// groupParticipantsForSender returns the group's participants, or an error if
// the sender is not one of them.
func (s *WSServer) groupParticipantsForSender(chatID, fromUserID ulid.ULID) ([]db.GetChatParticipantsRow, error) {
	participants, err := s.Deps.Store.GetChatParticipants(context.Background(), chatID.String())
	if err != nil {
		log.Printf("Failed to get chat participants for room %s: %v", chatID.String(), err)
		return nil, err
	}
	if !slices.ContainsFunc(participants, func(p db.GetChatParticipantsRow) bool { return p.UserID == fromUserID.String() }) {
		return nil, errNotChatParticipant
	}
	return participants, nil
}

// parseFileData decodes a stored file attachment, tolerating missing fields.
func parseFileData(raw []byte) *FileAttachment {
	if raw == nil {
		return nil
	}
	var fileData map[string]any
	if err := json.Unmarshal(raw, &fileData); err != nil {
		return nil
	}
	return &FileAttachment{
		FileUrl:  getStringFromMap(fileData, "fileUrl"),
		FileName: getStringFromMap(fileData, "name"),
		FileSize: getInt64FromMap(fileData, "size"),
		MimeType: getStringFromMap(fileData, "mimeType"),
	}
}

// parseULID parses an ID read from the database, returning the zero ULID
// instead of panicking on malformed data.
func parseULID(id string) ulid.ULID {
	parsed, err := ulid.Parse(id)
	if err != nil {
		log.Printf("Invalid ULID in database: %q", id)
	}
	return parsed
}

// fanOutGroupMessage delivers a group message to every other participant and
// records each recipient's status (read / delivered / sent) in one bulk insert.
// It returns the users who should also get a push notification.
func (s *WSServer) fanOutGroupMessage(message Message, messageID string, fromUserID, chatID ulid.ULID, participants []db.GetChatParticipantsRow) []string {
	var (
		needPush []string
		statuses = db.CreateMessageStatusesParams{MessageID: messageID}
	)
	addStatus := func(userID string, state db.MessageState) {
		statuses.UserIds = append(statuses.UserIds, userID)
		statuses.States = append(statuses.States, string(state))
	}

	for _, p := range participants {
		if p.UserID == fromUserID.String() {
			continue // Skip sender
		}
		pid, err := ulid.Parse(p.UserID)
		if err != nil {
			continue
		}

		if !s.Hub.IsUserOnline(pid) {
			addStatus(p.UserID, db.MessageStateSent)
			needPush = append(needPush, p.UserID)
			continue
		}

		s.SendToUserDistributed(pid, message)
		if s.Hub.IsUserActivelyViewingChat(pid, chatID.String()) {
			// Auto-mark as read since user is viewing the chat
			addStatus(p.UserID, db.MessageStateRead)
		} else {
			addStatus(p.UserID, db.MessageStateDelivered)
			needPush = append(needPush, p.UserID)
		}
	}

	if len(statuses.UserIds) > 0 {
		if err := s.Deps.Store.CreateMessageStatuses(context.Background(), statuses); err != nil {
			log.Printf("Failed to record group message status for chat %s: %v", chatID, err)
		}
	}
	return needPush
}

// senderInfoFromRow builds SenderInfo from columns already joined from users.
func senderInfoFromRow(senderID string, name, imageURL pgtype.Text) *SenderInfo {
	return &SenderInfo{
		ID:       senderID,
		Name:     helpers.PGTextToStringOrNil(name),
		ImageUrl: helpers.PGTextToStringOrNil(imageURL),
	}
}
