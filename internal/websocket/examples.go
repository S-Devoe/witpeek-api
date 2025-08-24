package ws

// Example integration with your router
// Add this to your router setup

/*
// Redis Setup (for distributed WebSocket across multiple servers):
func setupRedis() *redis.Client {
	rdb := redis.NewClient(&redis.Options{
		Addr:      // Handle different file t        // Generic file
        fileContent = `
            <a href="${file.url}" target="_blank" download="${file.fileName}">
                📄 ${file.fileName} (${formatFileSize(file.fileSize)})
            </a>`    if (file.mimeType.startsWith('image/')) {
        fileContent = `
            <img src="${file.url}" alt="${file.fileName}" style="max-width: 300px; max-height: 300px;">
            <p>📷 ${file.fileName} (${formatFileSize(file.fileSize)})</p>
        `;
    } else if (file.mimeType.startsWith('video/')) {
        fileContent = `
            <video controls style="max-width: 300px; max-height: 300px;">
                <source src="${file.url}" type="${file.mimeType}">`ost:6379", // Redis server address
		Password: "",               // No password
		DB:       0,                // Default database
	})
	return rdb
}

// In your router/router.go or main setup:

package main

import (
	"github.com/gofiber/fiber/v2"
	"github.com/redis/go-redis/v9"
	ws "github.com/witpeek/internal/websocket"
)

func setupWebSocketRoutes(app *fiber.App, rdb *redis.Client) {
	// Create and start the WebSocket hub
	hub := ws.NewHub()

	// Set Redis client for distributed messaging (optional)
	if rdb != nil {
		hub.SetRedisClient(rdb)
		// Start Redis subscriber for cross-server messaging
		go ws.StartRedisSubscriber(hub, rdb)
	}

	go hub.Run() // Start the hub in a goroutine

	// Create WebSocket server
	wsServer := ws.NewWSServer(hub, nil) // Pass your dependencies

	// WebSocket endpoint
	app.Get("/ws", wsServer.HandleWebSocket())

	// Optional: REST endpoints for chat functionality
	api := app.Group("/api/v1")

	// Create a group chat room
	api.Post("/chat/rooms", func(c *fiber.Ctx) error {
		type CreateRoomRequest struct {
			Name    string   `json:"name"`
			Members []string `json:"members"` // User IDs
		}

		var req CreateRoomRequest
		if err := c.BodyParser(&req); err != nil {
			return c.Status(400).JSON(fiber.Map{"error": "Invalid request"})
		}

		// Create room logic here
		// room := hub.CreateRoom(roomID, req.Name, creatorID, memberIDs)

		return c.JSON(fiber.Map{"message": "Room created"})
	})

	// Send message to room
	api.Post("/chat/rooms/:roomId/messages", func(c *fiber.Ctx) error {
		roomID := c.Params("roomId")

		type SendMessageRequest struct {
			Content string          `json:"content,omitempty"`
			File    *FileAttachment `json:"file,omitempty"`
		}

		var req SendMessageRequest
		if err := c.BodyParser(&req); err != nil {
			return c.Status(400).JSON(fiber.Map{"error": "Invalid request"})
		}

		// Get user ID from JWT token
		// userID := getUserFromToken(c)

		// Send text or file message based on content
		if req.File != nil {
			// hub.SendGroupFileMessage(userID, roomID, *req.File, req.Content)
		} else {
			// hub.SendGroupMessage(userID, roomID, req.Content)
		}

		return c.JSON(fiber.Map{"message": "Message sent"})
	})

	// Send personal message
	api.Post("/chat/personal/:userId", func(c *fiber.Ctx) error {
		toUserID := c.Params("userId")

		type SendMessageRequest struct {
			Content string           `json:"content"`
			File    *FileAttachment  `json:"file,omitempty"`
		}

		var req SendMessageRequest
		if err := c.BodyParser(&req); err != nil {
			return c.Status(400).JSON(fiber.Map{"error": "Invalid request"})
		}

		// Get sender user ID from JWT token
		// fromUserID := getUserFromToken(c)

		// Parse recipient user ID
		// toID, err := ulid.Parse(toUserID)

		// Send text or file message based on content
		if req.File != nil {
			// hub.SendPersonalFileMessage(fromUserID, toID, *req.File, req.Content)
		} else {
			// hub.SendPersonalMessage(fromUserID, toID, req.Content)
		}

		return c.JSON(fiber.Map{"message": "Message sent"})
	})
}

*/

// Example client-side usage:

/*
Frontend JavaScript example:

const ws = new WebSocket('ws://localhost:8080/ws?user_id=01234567890123456789012345');

ws.onopen = function(event) {
    console.log('Connected to WebSocket');
};

ws.onmessage = function(event) {
    const message = JSON.parse(event.data);
    console.log('Received message:', message);

    switch(message.type) {
        case 'chat':
            if (message.chat_type === 'personal') {
                displayPersonalMessage(message);
            } else if (message.chat_type === 'group') {
                displayGroupMessage(message);
            }
            break;
        case 'file':
            if (message.chat_type === 'personal') {
                displayPersonalFileMessage(message);
            } else if (message.chat_type === 'group') {
                displayGroupFileMessage(message);
            }
            break;
        case 'user_online':
            updateUserStatus(message.from, 'online');
            break;
        case 'user_offline':
            updateUserStatus(message.from, 'offline');
            break;
    }
};

// Send a personal text message
function sendPersonalMessage(toUserId, content) {
    const message = {
        type: 'chat',
        chat_type: 'personal',
        content: content,
        to: toUserId
    };
    ws.send(JSON.stringify(message));
}

// Send a personal file message
function sendPersonalFileMessage(toUserId, fileData, caption = '') {
    const message = {
        type: 'file',
        chat_type: 'personal',
        content: caption,
        file: {
            url: fileData.url,
            fileName: fileData.fileName,
            fileSize: fileData.fileSize,
            mimeType: fileData.mimeType
        },
        to: toUserId
    };
    ws.send(JSON.stringify(message));
}

// Send a group text message
function sendGroupMessage(roomId, content) {
    const message = {
        type: 'chat',
        chat_type: 'group',
        content: content,
        room_id: roomId
    };
    ws.send(JSON.stringify(message));
}

// Send a group file message
function sendGroupFileMessage(roomId, fileData, caption = '') {
    const message = {
        type: 'file',
        chat_type: 'group',
        content: caption,
        file: {
            url: fileData.url,
            fileName: fileData.fileName,
            fileSize: fileData.fileSize,
            mimeType: fileData.mimeType
        },
        room_id: roomId
    };
    ws.send(JSON.stringify(message));
}

// Display file message in UI
function displayPersonalFileMessage(message) {
    const chatContainer = document.getElementById('personal-chat');
    const fileElement = createFileElement(message.file, message.content);
    chatContainer.appendChild(fileElement);
}

function displayGroupFileMessage(message) {
    const chatContainer = document.getElementById('group-chat');
    const fileElement = createFileElement(message.file, message.content);
    chatContainer.appendChild(fileElement);
}

function createFileElement(file, caption) {
    const fileDiv = document.createElement('div');
    fileDiv.className = 'file-message';

    let fileContent = '';

    // Handle different file types
    if (file.mimeType.startsWith('image/')) {
        fileContent = `
            <img src="${file.url}" alt="${file.fileName}" style="max-width: 300px; max-height: 300px;">
            <p>📷 ${file.fileName} (${formatFileSize(file.fileSize)})</p>
        `;
    } else if (file.mimeType.startsWith('video/')) {
        fileContent = `
            <video controls style="max-width: 300px; max-height: 300px;">
                <source src="${file.url}" type="${file.mimeType}">
            </video>
            <p>🎥 ${file.fileName} (${formatFileSize(file.fileSize)})</p>
        `;
    } else if (file.mimeType.startsWith('audio/')) {
        fileContent = `
            <audio controls>
                <source src="${file.url}" type="${file.mimeType}">
            </audio>
            <p>🎵 ${file.fileName} (${formatFileSize(file.fileSize)})</p>
        `;
    } else {
        // Generic file
        fileContent = `
            <a href="${file.url}" target="_blank" download="${file.filename}">
                📄 ${file.filename} (${formatFileSize(file.filesize)})
            </a>
        `;
    }

    fileDiv.innerHTML = `
        ${fileContent}
        ${caption ? `<p class="caption">${caption}</p>` : ''}
    `;

    return fileDiv;
}

function formatFileSize(bytes) {
    if (bytes === 0) return '0 Bytes';
    const k = 1024;
    const sizes = ['Bytes', 'KB', 'MB', 'GB'];
    const i = Math.floor(Math.log(bytes) / Math.log(k));
    return parseFloat((bytes / Math.pow(k, i)).toFixed(2)) + ' ' + sizes[i];
}

// Example: Upload file and send
async function uploadAndSendFile(toUserId, file, caption = '') {
    try {
        // First upload to Cloudinary via your API
        const formData = new FormData();
        formData.append('file', file);

        const uploadResponse = await fetch('/api/v1/upload/', {
            method: 'POST',
            headers: {
                'Authorization': 'Bearer ' + getAuthToken()
            },
            body: formData
        });

        const uploadResult = await uploadResponse.json();

        // Then send the file message
        const fileData = {
            url: uploadResult.url,
            filename: file.name,
            filesize: file.size,
            mimetype: file.type
        };

        sendPersonalFileMessage(toUserId, fileData, caption);

    } catch (error) {
        console.error('File upload failed:', error);
    }
}

// PAGINATION EXAMPLES
// ====================

// Get paginated chat messages (default limit: 50)
function getMessagesHistory(chatId, cursor = "") {
    const messageRequest = {
        type: "get_messages",
        metadata: {
            chat_id: chatId,
            cursor: cursor,      // Empty for first page, use returned nextCursor for next page
            limit: 50           // Optional, defaults to 50 if not provided or 0
        }
    };

    ws.send(JSON.stringify(messageRequest));
}

// Get paginated file messages only
function getFileMessagesHistory(chatId, cursor = "") {
    const fileRequest = {
        type: "get_file_messages",
        metadata: {
            chat_id: chatId,
            cursor: cursor,
            limit: 25           // Custom limit for files (default 50)
        }
    };

    ws.send(JSON.stringify(fileRequest));
}

// Handle pagination responses
ws.onmessage = function(event) {
    const message = JSON.parse(event.data);

    switch(message.type) {
        case "messages_result":
            const result = message.metadata;
            console.log("Messages:", result.messages);
            console.log("Has more:", result.has_more);

            // Load next page if available
            if (result.has_more) {
                console.log("Next cursor:", result.next_cursor);
                // Use result.next_cursor to load next page
                // getMessagesHistory(chatId, result.next_cursor);
            }
            break;

        case "chat":
        case "file":
            // Handle real-time messages as before
            console.log("New message:", message);
            break;
    }
};

// Example: Load chat history on page load
function initializeChatHistory(chatId) {
    // Load first page of general messages
    getMessagesHistory(chatId);

    // Optionally load first page of files separately
    getFileMessagesHistory(chatId);
}

// Example: Infinite scroll implementation
let isLoadingMore = false;
let nextMessageCursor = "";

function loadMoreMessages(chatId) {
    if (isLoadingMore || !nextMessageCursor) return;

    isLoadingMore = true;
    getMessagesHistory(chatId, nextMessageCursor);
}

// Update cursor when receiving results
function handleMessagesResult(result) {
    isLoadingMore = false;

    // Append messages to your UI
    result.messages.forEach(msg => {
        appendMessageToUI(msg);
    });

    // Update cursor for next load
    if (result.has_more) {
        nextMessageCursor = result.next_cursor;
    } else {
        nextMessageCursor = ""; // No more messages
    }
}

*/
