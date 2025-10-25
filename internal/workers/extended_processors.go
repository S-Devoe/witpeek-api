package workers

import (
	"context"
	"fmt"
	"time"

	db "github.com/witpeek/internal/db/sqlc"
	"github.com/witpeek/internal/deps"
	"github.com/witpeek/internal/notifications"
)

// NotificationProcessor handles notification jobs
type NotificationProcessor struct {
	deps                *deps.Dependencies
	notificationService *notifications.NotificationService
}

// NewNotificationProcessor creates a new notification processor
func NewNotificationProcessor(deps *deps.Dependencies, notificationService *notifications.NotificationService) *NotificationProcessor {
	return &NotificationProcessor{
		deps:                deps,
		notificationService: notificationService,
	}
}

// JobType returns the job type this processor handles
func (p *NotificationProcessor) JobType() JobType {
	return JobTypeNotificationPush
}

// Info returns processor metadata
func (p *NotificationProcessor) Info() ProcessorInfo {
	return ProcessorInfo{
		Category:    CategoryNotifications,
		Description: "Handles push notifications",
		MaxRetries:  5,
		Timeout:     10 * time.Second,
	}
}

// Process processes notification jobs
func (p *NotificationProcessor) Process(ctx context.Context, job *Job) error {
	// Determine notification type from job payload
	notificationType, ok := job.Payload["notification_type"].(string)
	if !ok {
		return fmt.Errorf("invalid notification_type in job payload")
	}

	switch notificationType {
	case "chat":
		return p.processChatNotification(ctx, job)
	case "post":
		return p.processPostNotification(ctx, job)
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

	return p.notificationService.SendChatNotification(ctx, recipientID, senderName, message, chatID)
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

	latitude, ok := job.Payload["latitude"].(float64)
	if !ok {
		return fmt.Errorf("invalid latitude in post notification job payload")
	}

	longitude, ok := job.Payload["longitude"].(float64)
	if !ok {
		return fmt.Errorf("invalid longitude in post notification job payload")
	}

	return p.notificationService.SendPostNotification(ctx, postID, authorID, authorName, latitude, longitude)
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
		NotificationType: notificationType,
		ReferenceID:      referenceID,
		Data:             dataMap,
		CustomData:       customData,
	}

	return p.notificationService.SendNotification(ctx, req)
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

// MediaProcessor handles media processing jobs
type MediaProcessor struct {
	deps *deps.Dependencies
}

// NewMediaProcessor creates a new media processor
func NewMediaProcessor(deps *deps.Dependencies) *MediaProcessor {
	return &MediaProcessor{deps: deps}
}

// JobType returns the job type this processor handles
func (p *MediaProcessor) JobType() JobType {
	return JobTypeImageResize
}

// Info returns processor metadata
func (p *MediaProcessor) Info() ProcessorInfo {
	return ProcessorInfo{
		Category:    CategoryMedia,
		Description: "Handles image resizing",
		MaxRetries:  2,
		Timeout:     60 * time.Second,
	}
}

// Process processes media jobs
func (p *MediaProcessor) Process(ctx context.Context, job *Job) error {
	sourcePath, ok := job.Payload["source_path"].(string)
	if !ok {
		return fmt.Errorf("invalid source_path in media job payload")
	}

	targetPath, ok := job.Payload["target_path"].(string)
	if !ok {
		return fmt.Errorf("invalid target_path in media job payload")
	}

	operation, ok := job.Payload["operation"].(string)
	if !ok {
		return fmt.Errorf("invalid operation in media job payload")
	}

	// TODO: Implement actual media processing
	// This could use libraries like imaging, ffmpeg, etc.
	p.deps.Logger.PrintInfo("Media processed", map[string]string{
		"source_path": sourcePath,
		"target_path": targetPath,
		"operation":   operation,
	})

	return nil
}

// AnalyticsProcessor handles analytics jobs
type AnalyticsProcessor struct {
	deps *deps.Dependencies
}

// NewAnalyticsProcessor creates a new analytics processor
func NewAnalyticsProcessor(deps *deps.Dependencies) *AnalyticsProcessor {
	return &AnalyticsProcessor{deps: deps}
}

// JobType returns the job type this processor handles
func (p *AnalyticsProcessor) JobType() JobType {
	return JobTypeUserAnalytics
}

// Info returns processor metadata
func (p *AnalyticsProcessor) Info() ProcessorInfo {
	return ProcessorInfo{
		Category:    CategoryAnalytics,
		Description: "Handles user analytics events",
		MaxRetries:  3,
		Timeout:     5 * time.Second,
	}
}

// Process processes analytics jobs
func (p *AnalyticsProcessor) Process(ctx context.Context, job *Job) error {
	event, ok := job.Payload["event"].(string)
	if !ok {
		return fmt.Errorf("invalid event in analytics job payload")
	}

	userID, ok := job.Payload["user_id"].(string)
	if !ok {
		return fmt.Errorf("invalid user_id in analytics job payload")
	}

	// TODO: Implement actual analytics processing
	// This could send to analytics services like Mixpanel, Google Analytics, etc.
	p.deps.Logger.PrintInfo("Analytics event processed", map[string]string{
		"user_id": userID,
		"event":   event,
	})

	return nil
}

// NotificationCleanupProcessor handles cleanup of old notifications
type NotificationCleanupProcessor struct {
	deps *deps.Dependencies
}

// NewNotificationCleanupProcessor creates a new notification cleanup processor
func NewNotificationCleanupProcessor(deps *deps.Dependencies) *NotificationCleanupProcessor {
	return &NotificationCleanupProcessor{
		deps: deps,
	}
}

// JobType returns the job type this processor handles
func (p *NotificationCleanupProcessor) JobType() JobType {
	return JobTypeNotificationCleanup
}

// Info returns processor metadata
func (p *NotificationCleanupProcessor) Info() ProcessorInfo {
	return ProcessorInfo{
		Category:    CategorySystem,
		Description: "Cleans up old notifications and delivery logs",
		MaxRetries:  3,
		Timeout:     30 * time.Second,
	}
}

// Process processes notification cleanup jobs
func (p *NotificationCleanupProcessor) Process(ctx context.Context, job *Job) error {
	// Get cleanup threshold (default: 90 days ago)
	var days int = 90
	if daysValue, ok := job.Payload["days"].(float64); ok {
		days = int(daysValue)
	}

	cutoffTime := time.Now().AddDate(0, 0, -days)

	p.deps.Logger.PrintInfo("Starting notification cleanup", map[string]string{
		"cutoff_date": cutoffTime.Format("2006-01-02"),
		"days_old":    fmt.Sprintf("%d", days),
	})

	// Count notifications to be deleted
	notificationCount, err := p.deps.Store.CountOldNotifications(ctx, cutoffTime)
	if err != nil {
		return fmt.Errorf("failed to count old notifications: %w", err)
	}

	deliveryLogCount, err := p.deps.Store.CountOldDeliveryLogs(ctx, cutoffTime)
	if err != nil {
		return fmt.Errorf("failed to count old delivery logs: %w", err)
	}

	p.deps.Logger.PrintInfo("Cleanup targets identified", map[string]string{
		"notifications_to_delete": fmt.Sprintf("%d", notificationCount),
		"delivery_logs_to_delete": fmt.Sprintf("%d", deliveryLogCount),
	})

	// Early exit if nothing to delete
	if notificationCount == 0 && deliveryLogCount == 0 {
		p.deps.Logger.PrintInfo("No old notifications to cleanup", map[string]string{
			"cutoff_date": cutoffTime.Format("2006-01-02"),
		})
		return nil
	}

	// Cleanup notifications in batches
	const batchSize = 1000
	var notificationsDeleted int64

	if notificationCount > 0 {
		notificationBatches := (notificationCount + batchSize - 1) / batchSize

		for i := range notificationBatches {
			err := p.deps.Store.CleanupOldNotificationsBatch(ctx, db.CleanupOldNotificationsBatchParams{
				CreatedAt: cutoffTime,
				Limit:     batchSize,
			})
			if err != nil {
				p.deps.Logger.PrintError(err, map[string]string{
					"batch":  fmt.Sprintf("%d/%d", i+1, notificationBatches),
					"action": "cleanup_notifications_batch",
				})
				// Continue with next batch even if one fails
				continue
			}
			notificationsDeleted += batchSize
			if notificationsDeleted > notificationCount {
				notificationsDeleted = notificationCount
			}

			// Log progress every 10 batches
			if (i+1)%10 == 0 || i+1 == notificationBatches {
				p.deps.Logger.PrintInfo("Notification cleanup progress", map[string]string{
					"deleted": fmt.Sprintf("%d/%d", notificationsDeleted, notificationCount),
					"batch":   fmt.Sprintf("%d/%d", i+1, notificationBatches),
				})
			}

			// Small delay between batches to reduce database load
			if i+1 < notificationBatches {
				time.Sleep(100 * time.Millisecond)
			}
		}
	}

	// Cleanup delivery logs in batches
	var deliveryLogsDeleted int64

	if deliveryLogCount > 0 {
		deliveryLogBatches := (deliveryLogCount + batchSize - 1) / batchSize

		for i := range deliveryLogBatches {
			err := p.deps.Store.CleanupOldDeliveryLogsBatch(ctx, db.CleanupOldDeliveryLogsBatchParams{
				CreatedAt: cutoffTime,
				Limit:     batchSize,
			})
			if err != nil {
				p.deps.Logger.PrintError(err, map[string]string{
					"batch":  fmt.Sprintf("%d/%d", i+1, deliveryLogBatches),
					"action": "cleanup_delivery_logs_batch",
				})
				// Continue with next batch even if one fails
				continue
			}
			deliveryLogsDeleted += batchSize
			if deliveryLogsDeleted > deliveryLogCount {
				deliveryLogsDeleted = deliveryLogCount
			}

			// Log progress every 10 batches
			if (i+1)%10 == 0 || i+1 == deliveryLogBatches {
				p.deps.Logger.PrintInfo("Delivery log cleanup progress", map[string]string{
					"deleted": fmt.Sprintf("%d/%d", deliveryLogsDeleted, deliveryLogCount),
					"batch":   fmt.Sprintf("%d/%d", i+1, deliveryLogBatches),
				})
			}

			// Small delay between batches to reduce database load
			if i+1 < deliveryLogBatches {
				time.Sleep(100 * time.Millisecond)
			}
		}
	}

	p.deps.Logger.PrintInfo("Notification cleanup completed successfully", map[string]string{
		"cutoff_date":           cutoffTime.Format("2006-01-02"),
		"notifications_deleted": fmt.Sprintf("%d", notificationsDeleted),
		"delivery_logs_deleted": fmt.Sprintf("%d", deliveryLogsDeleted),
	})

	return nil
}
