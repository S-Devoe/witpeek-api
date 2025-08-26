package chats

import (
	"encoding/json"
	"log"
	"time"

	db "github.com/witpeek/internal/db/sqlc"
	ws "github.com/witpeek/internal/websocket"
)

type SenderInfo struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	ImageURL string `json:"imageUrl"`
}

type ChatMessagesResponse struct {
	ID               string             `json:"id"`
	ChatID           string             `json:"chatId"`
	SenderID         string             `json:"senderId"`
	Content          string             `json:"content"`
	MessageType      db.MType           `json:"messageType"`
	FileData         *ws.FileAttachment `json:"file,omitempty"`
	ReplyToMessageID *string            `json:"replyToMessageId,omitempty"`
	IsEdited         bool               `json:"isEdited"`
	EditedAt         *string            `json:"editedAt,omitempty"`
	CreatedAt        time.Time          `json:"createdAt"`
	UpdatedAt        time.Time          `json:"updatedAt"`
	Sender           SenderInfo         `json:"senderInfo"`
}

func transformChatMessages(rows []db.GetChatMessagesRow) []ChatMessagesResponse {
	var result []ChatMessagesResponse

	for _, row := range rows {
		var content, replyToMessageID, editedAtStr, senderName, senderImage string
		var fileMeta *ws.FileAttachment

		// Handle nullables from pgtype
		if row.Content.Valid {
			content = row.Content.String
		}
		if row.ReplyToMessageID.Valid {
			replyToMessageID = row.ReplyToMessageID.String
		}
		if row.EditedAt.Valid {
			editedAtStr = row.EditedAt.Time.Format(time.RFC3339)
		}
		if row.SenderName.Valid {
			senderName = row.SenderName.String
		}
		if row.SenderImageUrl.Valid {
			senderImage = row.SenderImageUrl.String
		}

		// 🔄 Unmarshal JSONB to FileMeta
		if len(row.FileData) > 0 {
			var fm ws.FileAttachment
			if err := json.Unmarshal(row.FileData, &fm); err == nil {
				fileMeta = &fm
			} else {
				// Optional: Log error or handle gracefully
				log.Printf("Failed to parse FileData JSON: %v", err)
			}
		}

		msg := ChatMessagesResponse{
			ID:          row.ID,
			ChatID:      row.ChatID,
			SenderID:    row.SenderID,
			Content:     content,
			MessageType: row.MessageType,
			FileData:    fileMeta,
			IsEdited:    row.IsEdited,
			CreatedAt:   row.CreatedAt,
			UpdatedAt:   row.UpdatedAt,
			Sender: SenderInfo{
				ID:       row.SenderID,
				Name:     senderName,
				ImageURL: senderImage,
			},
		}

		// Handle optional fields
		if row.ReplyToMessageID.Valid {
			msg.ReplyToMessageID = &replyToMessageID
		}
		if row.EditedAt.Valid {
			msg.EditedAt = &editedAtStr
		}

		result = append(result, msg)
	}

	return result
}
