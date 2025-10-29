package workers

import (
	"context"
	"fmt"
	"time"

	db "github.com/witpeek/internal/db/sqlc"
	"github.com/witpeek/internal/deps"
)

type NotificationCleanupProcessor struct {
	deps *deps.Dependencies
}

func NewNotificationCleanupProcessor(deps *deps.Dependencies) *NotificationCleanupProcessor {
	return &NotificationCleanupProcessor{
		deps: deps,
	}
}

func (p *NotificationCleanupProcessor) JobType() JobType {
	return JobTypeNotificationCleanup
}

func (p *NotificationCleanupProcessor) Info() ProcessorInfo {
	return ProcessorInfo{
		Category:    CategorySystem,
		Description: "Cleans up old notifications and delivery logs",
		MaxRetries:  3,
		Timeout:     30 * time.Second,
	}
}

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
