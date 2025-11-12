package workers

import (
	"context"
	"fmt"
	"strconv"
	"time"

	db "github.com/witpeek/internal/db/sqlc"
	"github.com/witpeek/internal/deps"
	"github.com/witpeek/internal/notifications"
)

const (
	NotificationTypeChat       = "chat"
	NotificationTypePost       = "post"
	NotificationTypeLivestream = "livestream"
)

type NotificationProcessor struct {
	deps                *deps.Dependencies
	notificationHandler *notifications.NotificationHandler
}

func NewNotificationProcessor(deps *deps.Dependencies, notificationHandler *notifications.NotificationHandler) *NotificationProcessor {
	return &NotificationProcessor{
		deps:                deps,
		notificationHandler: notificationHandler,
	}
}

func (p *NotificationProcessor) JobType() JobType {
	return JobTypeNotificationPush
}

func (p *NotificationProcessor) Info() ProcessorInfo {
	return ProcessorInfo{
		Category:    CategoryNotifications,
		Description: "Handles push notifications",
		MaxRetries:  5,
		Timeout:     10 * time.Second,
	}
}

func (p *NotificationProcessor) Process(ctx context.Context, job *Job) error {
	notificationType, ok := job.Payload["notification_type"].(string)

	if !ok {
		return fmt.Errorf("invalid notification_type in job payload")
	}

	switch notificationType {
	case NotificationTypeChat:
		return p.processChatNotification(ctx, job)
	case NotificationTypePost:
		return p.processPostNotification(ctx, job)
	case NotificationTypeLivestream:
		return p.processLivestreamNotification(ctx, job)
	default:
		return p.processGenericNotification(ctx, job)
	}
}

// processChatNotification handles chat notifications
func (p *NotificationProcessor) processChatNotification(ctx context.Context, job *Job) error {
	recipientID, ok := job.Payload["recipient_id"].(string)
	if !ok {
		return fmt.Errorf("invalid recipient_id in chat notification job payload")
	}

	senderName, ok := job.Payload["sender_name"].(string)
	if !ok {
		return fmt.Errorf("invalid sender_name in chat notification job payload")
	}

	message, ok := job.Payload["message"].(string)
	if !ok {
		return fmt.Errorf("invalid message in chat notification job payload")
	}

	chatID, ok := job.Payload["chat_id"].(string)
	if !ok {
		return fmt.Errorf("invalid chat_id in chat notification job payload")
	}

	return p.notificationHandler.SendChatNotification(ctx, recipientID, senderName, message, chatID)
}

// processPostNotification handles post notifications
func (p *NotificationProcessor) processPostNotification(ctx context.Context, job *Job) error {
	postID, ok := job.Payload["post_id"].(string)
	if !ok {
		return fmt.Errorf("invalid post_id in post notification job payload")
	}

	authorID, ok := job.Payload["author_id"].(string)
	if !ok {
		return fmt.Errorf("invalid author_id in post notification job payload")
	}

	authorName, ok := job.Payload["author_name"].(string)
	if !ok {
		return fmt.Errorf("invalid author_name in post notification job payload")
	}

	latitudeStr, ok := job.Payload["latitude"].(string)
	if !ok {
		return fmt.Errorf("invalid latitude in post notification job payload (not string)")
	}
	latitude, err := strconv.ParseFloat(latitudeStr, 64)
	if err != nil {
		return fmt.Errorf("invalid latitude value: %w", err)
	}

	longitudeStr, ok := job.Payload["longitude"].(string)
	if !ok {
		return fmt.Errorf("invalid longitude in post notification job payload (not string)")
	}
	longitude, err := strconv.ParseFloat(longitudeStr, 64)
	if err != nil {
		return fmt.Errorf("invalid longitude value: %w", err)
	}

	return p.notificationHandler.SendPostNotification(ctx, postID, authorID, authorName, latitude, longitude)
}

// processGenericNotification handles generic notifications
func (p *NotificationProcessor) processGenericNotification(ctx context.Context, job *Job) error {
	// Extract user IDs (can be single user or multiple)
	var userIDs []string

	if recipientID, ok := job.Payload["recipient_id"].(string); ok {
		userIDs = []string{recipientID}
	} else if userIDsInterface, ok := job.Payload["user_ids"].([]interface{}); ok {
		userIDs = make([]string, len(userIDsInterface))
		for i, userIDInterface := range userIDsInterface {
			userID, ok := userIDInterface.(string)
			if !ok {
				return fmt.Errorf("invalid user_id at index %d in user_ids array", i)
			}
			userIDs[i] = userID
		}
	} else {
		return fmt.Errorf("neither recipient_id nor user_ids found in job payload")
	}

	title, ok := job.Payload["title"].(string)
	if !ok {
		return fmt.Errorf("invalid title in notification job payload")
	}

	body, ok := job.Payload["body"].(string)
	if !ok {
		return fmt.Errorf("invalid body in notification job payload")
	}

	notificationType, ok := job.Payload["notification_type"].(string)
	if !ok {
		return fmt.Errorf("invalid notification_type in notification job payload")
	}

	// Extract optional fields
	referenceID, _ := job.Payload["reference_id"].(string)

	// Extract data map
	var dataMap map[string]string
	if dataInterface, ok := job.Payload["data"].(map[string]interface{}); ok {
		dataMap = make(map[string]string)
		for k, v := range dataInterface {
			if str, ok := v.(string); ok {
				dataMap[k] = str
			}
		}
	}

	// Extract custom data
	var customData map[string]interface{}
	if customDataInterface, ok := job.Payload["custom_data"].(map[string]interface{}); ok {
		customData = customDataInterface
	}

	req := notifications.NotificationRequest{
		UserIDs:          userIDs,
		Title:            title,
		Body:             body,
		NotificationType: db.NotificationType(notificationType),
		ReferenceID:      referenceID,
		Data:             dataMap,
		CustomData:       customData,
	}

	return p.notificationHandler.SendNotification(ctx, req)
}

// EmailNotificationProcessor handles email notifications
type EmailNotificationProcessor struct {
	deps *deps.Dependencies
}

// NewEmailNotificationProcessor creates a new email notification processor
func NewEmailNotificationProcessor(deps *deps.Dependencies) *EmailNotificationProcessor {
	return &EmailNotificationProcessor{deps: deps}
}

// JobType returns the job type this processor handles
func (p *EmailNotificationProcessor) JobType() JobType {
	return JobTypeNotificationEmail
}

// Info returns processor metadata
func (p *EmailNotificationProcessor) Info() ProcessorInfo {
	return ProcessorInfo{
		Category:    CategoryNotifications,
		Description: "Handles email notifications",
		MaxRetries:  3,
		Timeout:     15 * time.Second,
	}
}

// Process processes email notification jobs
func (p *EmailNotificationProcessor) Process(ctx context.Context, job *Job) error {
	email, ok := job.Payload["email"].(string)
	if !ok {
		return fmt.Errorf("invalid email in notification job payload")
	}

	subject, ok := job.Payload["subject"].(string)
	if !ok {
		return fmt.Errorf("invalid subject in notification job payload")
	}

	body, ok := job.Payload["body"].(string)
	if !ok {
		return fmt.Errorf("invalid body in notification job payload")
	}

	// TODO: Implement actual email sending
	// This could integrate with SendGrid, AWS SES, etc.
	p.deps.Logger.PrintInfo("Email sent", map[string]string{
		"email":   email,
		"subject": subject,
		"body":    body,
	})

	return nil
}
