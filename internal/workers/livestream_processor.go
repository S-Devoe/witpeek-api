package workers

import (
	"context"
	"fmt"

	"github.com/witpeek/helpers"
	db "github.com/witpeek/internal/db/sqlc"
	"github.com/witpeek/internal/fcm"
)

const (
	LiveStreamNotificationBatchSize = 1000
	LiveStreamRadius                = 10000 // 10km in meters
)

// Process processes live stream notification jobs
func (p *NotificationProcessor) processLivestreamNotification(ctx context.Context, job *Job) error {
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

	latitude, err := helpers.GetFloatValue(job.Payload, "latitude")
	if err != nil {
		return fmt.Errorf("invalid latitude value: %w", err)
	}

	longitude, err := helpers.GetFloatValue(job.Payload, "longitude")
	if err != nil {
		return fmt.Errorf("invalid longitude value: %w", err)
	}

	// Extract alert settings from job payload
	alertType, _ := job.Payload["alert_type"].(string)
	if alertType == "" {
		alertType = "public"
	}

	alertRadius, _ := helpers.GetFloatValue(job.Payload, "alert_radius")
	if alertRadius <= 0 {
		alertRadius = LiveStreamRadius
	}

	// Send notifications based on alert type
	return p.sendLiveStreamNotifications(ctx, streamID, hostID, hostName, title, latitude, longitude, alertType, alertRadius)
}

// sendLiveStreamNotifications sends notifications based on the host's alert settings.
// If alertType is "private", only trusted contacts are notified.
// If alertType is "public", followers, trusted contacts, and nearby users within alertRadius are notified.
func (p *NotificationProcessor) sendLiveStreamNotifications(ctx context.Context, streamID, hostID, hostName, title string, latitude, longitude float64, alertType string, alertRadius float64) error {
	notificationTitle := fmt.Sprintf("%s started an alert!", hostName)
	notificationBody := title
	notificationData := map[string]string{
		"type":      "live_stream",
		"stream_id": streamID,
		"host_id":   hostID,
	}

	// Track all user IDs to deduplicate
	allUserIDs := make(map[string]bool)

	if alertType == "private" {
		// Private: only notify trusted contacts
		p.deps.Logger.PrintInfo("Private alert — fetching trusted contacts only", map[string]string{
			"stream_id": streamID,
			"host_id":   hostID,
		})

		trustedIDs, err := p.fetchAllTrustedContacts(ctx, hostID)
		if err != nil {
			p.deps.Logger.PrintError(err, map[string]string{
				"error":     err.Error(),
				"action":    "fetch_trusted_contacts",
				"stream_id": streamID,
			})
		} else {
			for _, id := range trustedIDs {
				allUserIDs[id] = true
			}
			p.deps.Logger.PrintInfo("Fetched trusted contacts", map[string]string{
				"stream_id":     streamID,
				"contact_count": fmt.Sprintf("%d", len(trustedIDs)),
			})
		}
	} else {
		// Public: notify followers + trusted contacts + nearby users within alert radius

		// Step 1: Fetch followers
		p.deps.Logger.PrintInfo("Public alert — fetching followers", map[string]string{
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

		// Step 2: Fetch trusted contacts
		trustedIDs, err := p.fetchAllTrustedContacts(ctx, hostID)
		if err != nil {
			p.deps.Logger.PrintError(err, map[string]string{
				"error":     err.Error(),
				"action":    "fetch_trusted_contacts",
				"stream_id": streamID,
			})
		} else {
			for _, id := range trustedIDs {
				allUserIDs[id] = true
			}
		}

		// Step 3: Stream nearby users within the alert radius
		p.deps.Logger.PrintInfo("Streaming nearby users for live stream notification", map[string]string{
			"stream_id": streamID,
			"radius":    fmt.Sprintf("%.0fm", alertRadius),
		})

		nearbyCount, err := p.streamNearbyUsersWithRadius(ctx, hostID, latitude, longitude, alertRadius, allUserIDs)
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
	}

	// Send notifications to all unique users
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
		"alert_type":       alertType,
		"total_recipients": fmt.Sprintf("%d", len(uniqueUserIDs)),
	})

	return p.sendNotificationBatches(ctx, streamID, uniqueUserIDs, notificationTitle, notificationBody, notificationData)
}

// fetchAllTrustedContacts fetches all trusted contact IDs using cursor pagination
func (p *NotificationProcessor) fetchAllTrustedContacts(ctx context.Context, userID string) ([]string, error) {
	allContacts := make([]string, 0)
	batchSize := int32(1000)
	var cursor string

	for {
		contactIDs, err := p.deps.Store.GetTrustedContactIDs(ctx, db.GetTrustedContactIDsParams{
			Limit:  batchSize,
			UserID: userID,
			Cursor: cursor,
		})
		if err != nil {
			return allContacts, fmt.Errorf("failed to fetch trusted contacts with cursor %s: %w", cursor, err)
		}

		if len(contactIDs) == 0 {
			break
		}

		allContacts = append(allContacts, contactIDs...)
		cursor = contactIDs[len(contactIDs)-1]

		if len(contactIDs) < int(batchSize) {
			break
		}
	}

	return allContacts, nil
}

// streamNearbyUsersWithRadius is like streamNearbyUsers but uses a custom radius
func (p *NotificationProcessor) streamNearbyUsersWithRadius(ctx context.Context, hostID string, latitude, longitude, radius float64, userIDMap map[string]bool) (int, error) {
	batchSize := int32(1000)
	totalProcessed := 0
	emptyBatches := 0
	maxEmptyBatches := 3
	var cursor string

	for {
		nearbyUsers, err := p.deps.Store.GetNearbyUserIDsNotification(ctx, db.GetNearbyUserIDsNotificationParams{
			Limit:     batchSize,
			HostID:    hostID,
			Longitude: longitude,
			Latitude:  latitude,
			Radius:    radius,
			Cursor:    cursor,
		})

		if err != nil {
			return totalProcessed, fmt.Errorf("failed to fetch nearby users with cursor %s: %w", cursor, err)
		}

		if len(nearbyUsers) == 0 {
			emptyBatches++
			if emptyBatches >= maxEmptyBatches {
				break
			}
			continue
		}

		emptyBatches = 0

		for _, userID := range nearbyUsers {
			userIDMap[userID] = true
			totalProcessed++
		}

		cursor = nearbyUsers[len(nearbyUsers)-1]

		if len(nearbyUsers) < int(batchSize) {
			break
		}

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

// fetchAllFollowers fetches all followers in batches using cursor pagination (followers are typically < 10k)
func (p *NotificationProcessor) fetchAllFollowers(ctx context.Context, hostID string) ([]string, error) {
	allFollowers := make([]string, 0)
	batchSize := int32(1000)
	var cursor string // Start with empty cursor for first page

	for {
		followerRows, err := p.deps.Store.GetFollowerIDsByUserID(ctx, db.GetFollowerIDsByUserIDParams{
			Limit:      batchSize,
			FollowedID: hostID,
			Cursor:     cursor,
		})

		if err != nil {
			return allFollowers, fmt.Errorf("failed to fetch followers with cursor %s: %w", cursor, err)
		}

		if len(followerRows) == 0 {
			break
		}

		for _, row := range followerRows {
			allFollowers = append(allFollowers, row.UserID)
		}

		// Update cursor to the last follow record's cursor for next iteration
		// Since results are ordered by f.id DESC, the last item has the smallest follow ID
		cursor = followerRows[len(followerRows)-1].Cursor

		// If we got less than batch size, we're done
		if len(followerRows) < int(batchSize) {
			break
		}
	}

	return allFollowers, nil
}

func (p *NotificationProcessor) sendNotificationBatches(ctx context.Context, streamID string, userIDs []string, title, body string, data map[string]string) error {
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
