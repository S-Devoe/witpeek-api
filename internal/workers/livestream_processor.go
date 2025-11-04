package workers

import (
	"context"
	"fmt"
	"time"

	db "github.com/witpeek/internal/db/sqlc"
	"github.com/witpeek/internal/deps"
	"github.com/witpeek/internal/fcm"
)

const (
	LiveStreamNotificationBatchSize = 1000
	LiveStreamRadius                = 10000 // 10km in meters
)

// LiveStreamProcessor handles live stream notification jobs
type LiveStreamProcessor struct {
	deps *deps.Dependencies
}

// NewLiveStreamProcessor creates a new live stream processor
func NewLiveStreamProcessor(deps *deps.Dependencies) *LiveStreamProcessor {
	return &LiveStreamProcessor{
		deps: deps,
	}
}

// JobType returns the job type this processor handles
func (p *LiveStreamProcessor) JobType() JobType {
	return JobTypeLiveStreamNotification
}

// Info returns processor metadata
func (p *LiveStreamProcessor) Info() ProcessorInfo {
	return ProcessorInfo{
		Category:    CategoryNotifications,
		Description: "Sends live stream notifications to followers and nearby users",
		MaxRetries:  3,
		Timeout:     5 * time.Minute,
	}
}

// Process processes live stream notification jobs
func (p *LiveStreamProcessor) Process(ctx context.Context, job *Job) error {
	// Extract job payload
	streamID, ok := job.Payload["stream_id"].(string)
	if !ok {
		return fmt.Errorf("invalid stream_id in job payload")
	}

	hostID, ok := job.Payload["host_id"].(string)
	if !ok {
		return fmt.Errorf("invalid host_id in job payload")
	}

	hostName, ok := job.Payload["host_name"].(string)
	if !ok {
		return fmt.Errorf("invalid host_name in job payload")
	}

	title, ok := job.Payload["title"].(string)
	if !ok {
		return fmt.Errorf("invalid title in job payload")
	}

	latitude, ok := job.Payload["latitude"].(float64)
	if !ok {
		return fmt.Errorf("invalid latitude in job payload")
	}

	longitude, ok := job.Payload["longitude"].(float64)
	if !ok {
		return fmt.Errorf("invalid longitude in job payload")
	}

	// Send notifications
	return p.sendLiveStreamNotifications(ctx, streamID, hostID, hostName, title, latitude, longitude)
}

// sendLiveStreamNotifications sends notifications to followers and nearby users in efficient batches
func (p *LiveStreamProcessor) sendLiveStreamNotifications(ctx context.Context, streamID, hostID, hostName, title string, latitude, longitude float64) error {
	notificationTitle := fmt.Sprintf("%s is live!", hostName)
	notificationBody := title
	notificationData := map[string]string{
		"type":      "live_stream",
		"stream_id": streamID,
		"host_id":   hostID,
	}

	// Track all user IDs to deduplicate
	allUserIDs := make(map[string]bool)

	// Step 1: Get followers in batches
	followerCount, err := p.deps.Store.CountFollowersForLiveStream(ctx, hostID)
	if err != nil {
		p.deps.Logger.PrintError(err, map[string]string{
			"error":     err.Error(),
			"action":    "count_followers",
			"stream_id": streamID,
			"host_id":   hostID,
		})
	} else if followerCount > 0 {
		p.deps.Logger.PrintInfo("Processing followers for live stream notification", map[string]string{
			"stream_id":      streamID,
			"host_id":        hostID,
			"follower_count": fmt.Sprintf("%d", followerCount),
		})

		// Process followers in database-level batches
		totalBatches := (int(followerCount) + LiveStreamNotificationBatchSize - 1) / LiveStreamNotificationBatchSize
		for batch := 0; batch < totalBatches; batch++ {
			offset := int32(batch * LiveStreamNotificationBatchSize)

			followerIDs, err := p.deps.Store.GetFollowerIDsForLiveStreamNotification(ctx, db.GetFollowerIDsForLiveStreamNotificationParams{
				FollowedID: hostID,
				Limit:      int32(LiveStreamNotificationBatchSize),
				Offset:     offset,
			})

			if err != nil {
				p.deps.Logger.PrintError(err, map[string]string{
					"error":     err.Error(),
					"action":    "get_followers_batch",
					"stream_id": streamID,
					"batch":     fmt.Sprintf("%d/%d", batch+1, totalBatches),
				})
				continue
			}

			// Add to all user IDs
			for _, followerID := range followerIDs {
				allUserIDs[followerID] = true
			}
		}
	}

	// Step 2: Get nearby users in batches (within 10km radius)
	nearbyCount, err := p.deps.Store.CountNearbyUsersForLiveStream(ctx, db.CountNearbyUsersForLiveStreamParams{
		ID:            hostID,
		StMakepoint:   longitude,
		StMakepoint_2: latitude,
	})

	if err != nil {
		p.deps.Logger.PrintError(err, map[string]string{
			"error":     err.Error(),
			"action":    "count_nearby_users",
			"stream_id": streamID,
		})
	} else if nearbyCount > 0 {
		p.deps.Logger.PrintInfo("Processing nearby users for live stream notification", map[string]string{
			"stream_id":    streamID,
			"nearby_count": fmt.Sprintf("%d", nearbyCount),
			"radius":       "10km",
		})

		// Process nearby users in database-level batches
		totalBatches := (int(nearbyCount) + LiveStreamNotificationBatchSize - 1) / LiveStreamNotificationBatchSize
		for batch := 0; batch < totalBatches; batch++ {
			offset := int32(batch * LiveStreamNotificationBatchSize)

			nearbyUserIDs, err := p.deps.Store.GetNearbyUserIDsForLiveStreamNotification(ctx, db.GetNearbyUserIDsForLiveStreamNotificationParams{
				HostID:      hostID,
				Longitude:   longitude,
				Latitude:    latitude,
				LimitCount:  int32(LiveStreamNotificationBatchSize),
				OffsetCount: offset,
			})

			if err != nil {
				p.deps.Logger.PrintError(err, map[string]string{
					"error":     err.Error(),
					"action":    "get_nearby_users_batch",
					"stream_id": streamID,
					"batch":     fmt.Sprintf("%d/%d", batch+1, totalBatches),
				})
				continue
			}

			// Add to all user IDs (deduplication happens automatically with map)
			for _, userID := range nearbyUserIDs {
				allUserIDs[userID] = true
			}
		}
	}

	// Step 3: Convert map to slice
	uniqueUserIDs := make([]string, 0, len(allUserIDs))
	for userID := range allUserIDs {
		uniqueUserIDs = append(uniqueUserIDs, userID)
	}

	if len(uniqueUserIDs) == 0 {
		p.deps.Logger.PrintInfo("No users to notify for live stream", map[string]string{
			"stream_id": streamID,
			"host_id":   hostID,
		})
		return nil
	}

	p.deps.Logger.PrintInfo("Sending live stream notifications", map[string]string{
		"stream_id":        streamID,
		"total_recipients": fmt.Sprintf("%d", len(uniqueUserIDs)),
	})

	// Step 4: Send notifications in FCM batches (500 at a time to respect FCM limits)
	const fcmBatchSize = 500
	totalFCMBatches := (len(uniqueUserIDs) + fcmBatchSize - 1) / fcmBatchSize

	for i := 0; i < totalFCMBatches; i++ {
		start := i * fcmBatchSize
		end := start + fcmBatchSize
		if end > len(uniqueUserIDs) {
			end = len(uniqueUserIDs)
		}

		batchUserIDs := uniqueUserIDs[start:end]

		// Get FCM tokens for this batch of users
		allTokens := make([]string, 0)
		for _, userID := range batchUserIDs {
			devices, err := p.deps.Store.GetActiveDevicesByUserID(ctx, userID)
			if err != nil {
				p.deps.Logger.PrintError(err, map[string]string{
					"error":   err.Error(),
					"user_id": userID,
					"action":  "get_active_devices",
				})
				continue
			}

			for _, device := range devices {
				if device.DeviceToken != "" {
					allTokens = append(allTokens, device.DeviceToken)
				}
			}
		}

		if len(allTokens) == 0 {
			continue
		}

		// Send multicast notification via FCM
		if p.deps.FCMService != nil {
			// Prepare FCM payload
			fcmPayload := fcm.NotificationPayload{
				Title:            notificationTitle,
				Body:             notificationBody,
				Data:             notificationData,
				NotificationType: "live_stream",
				ReferenceID:      streamID,
			}

			_, err := p.deps.FCMService.SendToTokens(ctx, allTokens, fcmPayload)
			if err != nil {
				p.deps.Logger.PrintError(err, map[string]string{
					"error":       err.Error(),
					"action":      "send_fcm_multicast",
					"stream_id":   streamID,
					"batch":       fmt.Sprintf("%d/%d", i+1, totalFCMBatches),
					"token_count": fmt.Sprintf("%d", len(allTokens)),
				})
				continue
			}

			p.deps.Logger.PrintInfo("Sent live stream notification batch", map[string]string{
				"stream_id":   streamID,
				"batch":       fmt.Sprintf("%d/%d", i+1, totalFCMBatches),
				"token_count": fmt.Sprintf("%d", len(allTokens)),
			})
		} else {
			p.deps.Logger.PrintWarn("FCM service not available, skipping notification batch", map[string]string{
				"stream_id": streamID,
				"batch":     fmt.Sprintf("%d/%d", i+1, totalFCMBatches),
			})
		}
	}

	return nil
}
