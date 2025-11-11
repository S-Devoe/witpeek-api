package workers

import (
	"context"
	"fmt"
	"strconv"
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

	// Send notifications
	return p.sendLiveStreamNotifications(ctx, streamID, hostID, hostName, title, latitude, longitude)
}

// sendLiveStreamNotifications sends notifications to followers and nearby users in efficient batches
func (p *LiveStreamProcessor) sendLiveStreamNotifications(ctx context.Context, streamID, hostID, hostName, title string, latitude, longitude float64) error {
	notificationTitle := fmt.Sprintf("%s started an alert!", hostName)
	notificationBody := title
	notificationData := map[string]string{
		"type":      "live_stream",
		"stream_id": streamID,
		"host_id":   hostID,
	}

	// Track all user IDs to deduplicate
	allUserIDs := make(map[string]bool)

	// Step 1: Get ALL followers efficiently (followers are usually < 10k per user)
	p.deps.Logger.PrintInfo("Fetching followers for live stream notification", map[string]string{
		"stream_id": streamID,
		"host_id":   hostID,
	})

	followerIDs, err := p.fetchAllFollowers(ctx, hostID)
	if err != nil {
		p.deps.Logger.PrintError(err, map[string]string{
			"error":     err.Error(),
			"action":    "fetch_all_followers",
			"stream_id": streamID,
		})
	} else {
		for _, followerID := range followerIDs {
			allUserIDs[followerID] = true
		}
		p.deps.Logger.PrintInfo("Fetched followers", map[string]string{
			"stream_id":      streamID,
			"follower_count": fmt.Sprintf("%d", len(followerIDs)),
		})
	}

	// Step 2: Stream nearby users efficiently (can be 100k+)
	p.deps.Logger.PrintInfo("Streaming nearby users for live stream notification", map[string]string{
		"stream_id": streamID,
		"radius":    "10km",
	})

	nearbyCount, err := p.streamNearbyUsers(ctx, hostID, latitude, longitude, allUserIDs)
	if err != nil {
		p.deps.Logger.PrintError(err, map[string]string{
			"error":     err.Error(),
			"action":    "stream_nearby_users",
			"stream_id": streamID,
		})
	} else {
		p.deps.Logger.PrintInfo("Streamed nearby users", map[string]string{
			"stream_id":    streamID,
			"nearby_count": fmt.Sprintf("%d", nearbyCount),
		})
	}

	// Step 3: Send notifications to all unique users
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

	return p.sendNotificationBatches(ctx, streamID, uniqueUserIDs, notificationTitle, notificationBody, notificationData)
}

// fetchAllFollowers fetches all followers in batches (followers are typically < 10k)
func (p *LiveStreamProcessor) fetchAllFollowers(ctx context.Context, hostID string) ([]string, error) {
	allFollowers := make([]string, 0)
	offset := int32(0)
	batchSize := int32(1000)

	for {
		followers, err := p.deps.Store.GetFollowerIDsForLiveStreamNotification(ctx, db.GetFollowerIDsForLiveStreamNotificationParams{
			FollowedID: hostID,
			Limit:      batchSize,
			Offset:     offset,
		})

		if err != nil {
			return allFollowers, fmt.Errorf("failed to fetch followers at offset %d: %w", offset, err)
		}

		if len(followers) == 0 {
			break
		}

		allFollowers = append(allFollowers, followers...)

		// If we got less than batch size, we're done
		if len(followers) < int(batchSize) {
			break
		}

		offset += batchSize
	}

	return allFollowers, nil
}

// streamNearbyUsers streams nearby users in batches without loading all into memory at once
func (p *LiveStreamProcessor) streamNearbyUsers(ctx context.Context, hostID string, latitude, longitude float64, userIDMap map[string]bool) (int, error) {
	offset := int32(0)
	batchSize := int32(1000)
	totalProcessed := 0
	emptyBatches := 0
	maxEmptyBatches := 3 // Stop after 3 consecutive empty batches

	for {
		// Fetch next batch of nearby users
		nearbyUsers, err := p.deps.Store.GetNearbyUserIDsForLiveStreamNotification(ctx, db.GetNearbyUserIDsForLiveStreamNotificationParams{
			HostID:      hostID,
			Longitude:   longitude,
			Latitude:    latitude,
			LimitCount:  batchSize,
			OffsetCount: offset,
		})

		if err != nil {
			return totalProcessed, fmt.Errorf("failed to fetch nearby users at offset %d: %w", offset, err)
		}

		if len(nearbyUsers) == 0 {
			emptyBatches++
			if emptyBatches >= maxEmptyBatches {
				break
			}
			offset += batchSize
			continue
		}

		emptyBatches = 0 // Reset counter on successful batch

		// Add to map (automatic deduplication)
		for _, userID := range nearbyUsers {
			userIDMap[userID] = true
			totalProcessed++
		}

		// If we got less than batch size, we're likely done
		if len(nearbyUsers) < int(batchSize) {
			break
		}

		offset += batchSize

		// Safety limit: stop after processing 100k nearby users
		if totalProcessed >= 100000 {
			p.deps.Logger.PrintWarn("Reached safety limit for nearby users", map[string]string{
				"total_processed": fmt.Sprintf("%d", totalProcessed),
				"action":          "stream_nearby_users",
			})
			break
		}
	}

	return totalProcessed, nil
}

// sendNotificationBatches sends notifications in FCM-compatible batches
func (p *LiveStreamProcessor) sendNotificationBatches(ctx context.Context, streamID string, userIDs []string, title, body string, data map[string]string) error {
	// Send notifications in FCM batches (500 at a time to respect FCM limits)
	const fcmBatchSize = 500
	totalFCMBatches := (len(userIDs) + fcmBatchSize - 1) / fcmBatchSize

	successCount := 0
	failureCount := 0

	for i := range totalFCMBatches {
		start := i * fcmBatchSize
		end := min(start+fcmBatchSize, len(userIDs))
		batchUserIDs := userIDs[start:end]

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

		if p.deps.FCMService != nil {
			fcmPayload := fcm.NotificationPayload{
				Title:            title,
				Body:             body,
				Data:             data,
				NotificationType: "live_stream",
				ReferenceID:      streamID,
			}

			results, err := p.deps.FCMService.SendToTokens(ctx, allTokens, fcmPayload)
			if err != nil {
				p.deps.Logger.PrintError(err, map[string]string{
					"error":       err.Error(),
					"action":      "send_fcm_multicast",
					"stream_id":   streamID,
					"batch":       fmt.Sprintf("%d/%d", i+1, totalFCMBatches),
					"token_count": fmt.Sprintf("%d", len(allTokens)),
				})
				failureCount += len(allTokens)
				continue
			}

			for _, result := range results {
				if result.Success {
					successCount++
				} else {
					failureCount++
				}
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

	p.deps.Logger.PrintInfo("Live stream notifications completed", map[string]string{
		"stream_id":     streamID,
		"success_count": fmt.Sprintf("%d", successCount),
		"failure_count": fmt.Sprintf("%d", failureCount),
		"total_users":   fmt.Sprintf("%d", len(userIDs)),
	})

	return nil
}
