package ws

import "github.com/gofiber/fiber/v2"

// WebSocketDocs provides Swagger documentation for the WebSocket chat system
// @Summary WebSocket Chat Endpoint
// @Description Connect to WebSocket endpoint for real-time chat communication
// @Description
// @Description **Connection URL:** `wss://the-api-domain/ws?token=JWT_TOKEN`
// @Description
// @Description **Authentication:** JWT token required as query parameter
// @Description
// @Description **Message Format:** All messages use event-based structure with "event" and "data" fields
// @Description
// @Description All WebSocket messages use the following general structure:
// @Description ```json
// @Description {
// @Description   "event": "event_name",
// @Description   "data": { ... }
// @Description }
// @Description ```
// @Description ## Outgoing Messages (Client -> Server)
// @Description
// @Description ### 1. Send Chat Message
// @Description ```json
// @Description {
// @Description   "event": "chat_message",
// @Description   "data": {
// @Description     "content": "Hello there!",
// @Description     "chatType": "personal",
// @Description     "to": "01HJQM9X7G8YK2N3P4QRST6VWX"
// @Description     "chatId": "01HJQM9X7G8YK2N3P4QRST6VWX"  // For legacy support
// @Description   }
// @Description }
// @Description ```
// @Description
// @Description ### 2. File Message
// @Description ```json
// @Description {
// @Description   "event": "file_message",
// @Description   "data": {
// @Description     "content": "Check out this nice picture",
// @Description     "chatType": "personal",
// @Description     "to": "01HJQM9X7G8YK2N3P4QRST6VWX",
// @Description     "file": {
// @Description       "fileUrl": "https://res.cloudinary.com/example/document.pdf",
// @Description       "fileName": "document.pdf",
// @Description       "fileSize": 1024000,
// @Description       "mimeType": "can be one of application/pdf, image/jpeg, video/mp4, etc."
// @Description     }
// @Description   }
// @Description }
// @Description ```
// @Description
// @Description ### 3. Typing Indicators
// @Description ```json
// @Description {
// @Description   "event": "typing_start",
// @Description   "data": {
// @Description     "chatId": "01HJQM9X7G8YK2N3P4QRST6VWX",
// @Description     "chatType": "personal",
// @Description   }
// @Description }
// @Description ```
// @Description
// @Description ```json
// @Description {
// @Description   "event": "typing_stop",
// @Description   "data": {
// @Description     "chatId": "01HJQM9X7G8YK2N3P4QRST6VWX",
// @Description     "chatType": "personal",
// @Description   }
// @Description }
// @Description ```
// @Description
// @Description
// @Description
// @Description ### 4. Read Receipt
// @Description ```json
// @Description {
// @Description   "event": "read_receipt",
// @Description   "data": {
// @Description     "chatId": "chat_123",
// @Description     "lastReadMessageId": "01HJQM9X7G8YK2N3P4QRST6VWX"
// @Description   }
// @Description }
// @Description ```
// @Description
// @Description ### 5. Chat Focus/Blur
// @Description ```json
// @Description {
// @Description   "event": "chat_focus",
// @Description   "data": {
// @Description     "roomId": "chat_123"
// @Description   }
// @Description }
// @Description ```
// @Description
// @Description ### 6. Get Message History
// @Description ```json
// @Description {
// @Description   "event": "get_messages",
// @Description   "data": {
// @Description     "chatId": "chat_123",
// @Description     "cursor": "01HJQM9X7G8YK2N3P4QRST6VWX",
// @Description     "limit": 25
// @Description   }
// @Description }
// @Description ```
// @Description
// @Description ### 7. Get File Messages
// @Description ```json
// @Description {
// @Description   "event": "get_file_messages",
// @Description   "data": {
// @Description     "chatId": "chat_123",
// @Description     "cursor": "01HJQM9X7G8YK2N3P4QRST6VWX",
// @Description     "limit": 10
// @Description   }
// @Description }
// @Description ```
// @Description
// @Description
// @Description ## Incoming Messages (Server -> Client)
// @Description
// @Description ### 1. Chat Message
// @Description ```json
// @Description {
// @Description   "event": "chat_message",
// @Description   "data": {
// @Description     "id": "01HJQM9X7G8YK2N3P4QRST6VWX",
// @Description     "chatId": "01HJQM9X7G8YK2N3P4QRST6VWX",
// @Description     "content": "Hello there!",
// @Description     "chatType": "personal",
// @Description     "to": "01HJQM9X7G8YK2N3P4QRST6VWX",
// @Description     "from": "01HJQM9X7G8YK2N3P4QRST6VWX",
// @Description     "timestamp": "2025-08-26T13:06:50.540305+01:00",
// @Description     "senderInfo":  {
// @Description            "id":"01K2PRBZMSZPKP83ASEKSZGBE3",
// @Description        "imageUrl": "https://res.cloudinary.com/deverzv03/image/upload/v1755767858/test-image_1755767762.jpg",
// @Description        "name": "Deevoe My Gee"
// @Description   }
// @Description
// @Description ```
// @Description
// @Description ### 2. User Online
// @Description ```json
// @Description {
// @Description   "event": "user_online",
// @Description   "data": {
// @Description     "id": "01HJQM9X7G8YK2N3P4QRST6VWX",
// @Description     "chatId": "0000000000000000000000", NOTE: you don't need this, so it will return 0s
// @Description     "chatType": "",
// @Description     "from": "01HJQM9X7G8YK2N3P4QRST6VWX",
// @Description     "timestamp": "2025-08-26T13:06:50.540305+01:00",
// @Description     "senderInfo":  {
// @Description            "id":"01K2PRBZMSZPKP83ASEKSZGBE3",
// @Description        "imageUrl": "https://res.cloudinary.com/deverzv03/image/upload/v1755767858/test-image_1755767762.jpg",
// @Description        "name": "Deevoe My Gee"
// @Description   }
// @Description
// @Description ```
// @Description ### 3. Typing Indicators
// @Description ```json
// @Description {
// @Description   "event": "typing_start",
// @Description   "data": {
// @Description     "id": "01HJQM9X7G8YK2N3P4QRST6VWX",
// @Description     "chatId": "01HJQM9X7G8YK2N3P4QRST6VWX",
// @Description     "from": "01HJQM9X7G8YK2N3P4QRST6VWX",
// @Description     "timestamp": "2025-08-26T13:06:50.540305+01:00",
// @Description     "chatType": "",
// @Description     "senderInfo":  {
// @Description        "id":"01K2PRBZMSZPKP83ASEKSZGBE3",
// @Description        "imageUrl": "https://res.cloudinary.com/deverzv03/image/upload/v1755767858/test-image_1755767762.jpg",
// @Description        "name": "Deevoe My Gee"
// @Description   }
// @Description   }
// @Description }
// @Description ```
// @Description
// @Description ```json
// @Description {
// @Description   "event": "typing_stop",
// @Description   "data": {
// @Description     "id": "01HJQM9X7G8YK2N3P4QRST6VWX",
// @Description     "chatId": "01HJQM9X7G8YK2N3P4QRST6VWX",
// @Description     "from": "01HJQM9X7G8YK2N3P4QRST6VWX",
// @Description     "timestamp": "2025-08-26T13:06:50.540305+01:00",
// @Description     "chatType": "",
// @Description     "senderInfo":  {
// @Description        "id":"01K2PRBZMSZPKP83ASEKSZGBE3",
// @Description        "imageUrl": "https://res.cloudinary.com/deverzv03/image/upload/v1755767858/test-image_1755767762.jpg",
// @Description        "name": "Deevoe My Gee"
// @Description   }
// @Description   }
// @Description }
// @Description ```
// @Description
// @Description **Server Responses:**
// @Description
// @Description ### Message History Response
// @Description ```json
// @Description {
// @Description   "event": "messages_result",
// @Description   "data": {
// @Description     "messages": [...],
// @Description     "hasMore": true,
// @Description     "nextCursor": "01HJQM9X7G8YK2N3P4QRST6VWX"
// @Description   }
// @Description }
// @Description ```
// @Description
// @Description ### Error Response
// @Description ```json
// @Description {
// @Description   "event": "error",
// @Description   "data": {
// @Description     "content": "Invalid message format"
// @Description   }
// @Description }
// @Description ```
// @Description
// @Description **Legacy Support:** The system also supports the old flat message format for backward compatibility
// @Description
// @Description **Features:**
// @Description - Event-based message structure for better organization
// @Description - Personal and group chat support
// @Description - File sharing with Cloudinary integration
// @Description - Real-time typing indicators
// @Description - Read receipt tracking with chatId and lastReadMessageId
// @Description - Message history pagination (25 messages per page)
// @Description - Multi-device support
// @Description - Automatic connection cleanup
// @Description - JWT-based authentication
// @Tags WebSocket
// @Security BearerAuth
// @Param token query string true "JWT token used for authenticating the WebSocket connection"
// @Router /ws [get]
func WebSocketDocs(c *fiber.Ctx) {
	// This function exists only for Swagger documentation purposes.
	// The actual WebSocket handling is done in the ScalableHub.
}
