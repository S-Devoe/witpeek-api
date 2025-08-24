package ws

import "github.com/gofiber/fiber/v2"

// @Description Connect to `wss://yourdomain.com/ws/chat`
// @Description
// @Description **Message format (JSON):**
// @Description ```json
// @Description {
// @Description   "type": "chat",
// @Description   "message": "Hello there"
// @Description }
// @Description ```
// @Tags WebSocket
func WebSocketDocs(c *fiber.Ctx) {
	// This function is only for Swagger docs.
}
