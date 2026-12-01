package notifications

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/witpeek/helpers"
	db "github.com/witpeek/internal/db/sqlc"
	"github.com/witpeek/internal/fcm"
)

const (
	// Redis cache key prefixes
	DeviceTokensCachePrefix   = "device_tokens:"   // device_tokens:user_id -> []token
	ActiveTokensCachePrefix   = "active_tokens:"   // active_tokens:token -> last_used_timestamp
	NotificationCachePrefix   = "notifications:"   // notifications:user_id -> []notification
	DeliveryStatusCachePrefix = "delivery_status:" // delivery_status:notification_id -> status

	// Cache TTL durations
	DeviceTokensCacheTTL   = 24 * time.Hour     // Cache device tokens for 24 hours
	ActiveTokensCacheTTL   = 7 * 24 * time.Hour // Cache active status for 7 days
	NotificationCacheTTL   = 6 * time.Hour      // Cache notifications for 6 hours
	DeliveryStatusCacheTTL = 24 * time.Hour     // Cache delivery status for 24 hours

	// Cleanup intervals
	InactiveDeviceThreshold = 90 * 24 * time.Hour // 90 days
	CleanupBatchSize        = 1000                // Process cleanup in batches

	// Performance tuning constants
	MaxFollowersWarningThreshold = 10000 // Log warning for large follower counts
	MaxNotificationBatchSize     = 1000  // FCM batch size for large notifications
	BatchDelayMs                 = 100   // Delay between batches in milliseconds
)

// NotificationRequest represents a notification request
type NotificationRequest struct {
	UserIDs          []string               `json:"user_ids"`
	Title            string                 `json:"title"`
	Body             string                 `json:"body"`
	NotificationType db.NotificationType    `json:"notification_type"`
	ReferenceID      string                 `json:"reference_id,omitempty"`
	Data             map[string]string      `json:"data,omitempty"`
	CustomData       map[string]interface{} `json:"custom_data,omitempty"`
}

// DeviceRegistration represents device registration data
type DeviceRegistration struct {
	UserID      string        `json:"user_id"`
	DeviceToken string        `json:"device_token"`
	DeviceType  db.DeviceType `json:"device_type"` // ios, android, web
	DeviceName  string        `json:"device_name"`
	AppVersion  string        `json:"app_version"`
	OSVersion   string        `json:"os_version"`
	DeviceID    string        `json:"device_id"`
}

// RegisterDevice registers or updates a device token
func (h *NotificationHandler) RegisterDevice(ctx context.Context, reg DeviceRegistration) error {
	// Generate device ID
	id, err := helpers.GenerateULID()
	if err != nil {
		return fmt.Errorf("failed to generate device ID: %w", err)
	}

	// Register device in database
	_, err = h.Deps.Store.RegisterDeviceToken(ctx, db.RegisterDeviceTokenParams{
		ID:          id.String(),
		UserID:      reg.UserID,
		DeviceToken: reg.DeviceToken,
		DeviceType:  reg.DeviceType,
		DeviceName:  pgTextFromString(reg.DeviceName),
		AppVersion:  pgTextFromString(reg.AppVersion),
		OsVersion:   pgTextFromString(reg.OSVersion),
		DeviceID:    pgTextFromString(reg.DeviceID),
	})
	if err != nil {
		return fmt.Errorf("failed to register device in database: %w", err)
	}

	// Invalidate user's device tokens cache
	err = h.invalidateUserDeviceCache(ctx, reg.UserID)
	if err != nil {
		h.Deps.Logger.PrintError(err, map[string]string{
			"user_id": reg.UserID,
			"action":  "invalidate_device_cache",
		})
	}

	// Update active tokens cache
	err = h.updateActiveTokenCache(ctx, reg.DeviceToken)
	if err != nil {
		h.Deps.Logger.PrintError(err, map[string]string{
			"device_token": reg.DeviceToken,
			"action":       "update_active_cache",
		})
	}

	return nil
}

// DeactivateDevice deactivates a device token
func (h *NotificationHandler) DeactivateDevice(ctx context.Context, deviceToken string) error {
	// Get device info to find user ID
	devices, err := h.getDevicesByToken(ctx, deviceToken)
	if err != nil {
		return fmt.Errorf("failed to get device info: %w", err)
	}

	// Deactivate in database
	err = h.Deps.Store.DeactivateDevice(ctx, deviceToken)
	if err != nil {
		return fmt.Errorf("failed to deactivate device: %w", err)
	}

	// Invalidate caches
	for _, device := range devices {
		err = h.invalidateUserDeviceCache(ctx, device.UserID)
		if err != nil {
			h.Deps.Logger.PrintError(err, map[string]string{
				"user_id": device.UserID,
				"action":  "invalidate_device_cache_on_deactivate",
			})
		}
	}

	// Remove from active tokens cache
	err = h.removeActiveTokenCache(ctx, deviceToken)
	if err != nil {
		h.Deps.Logger.PrintError(err, map[string]string{
			"device_token": deviceToken,
			"action":       "remove_active_cache",
		})
	}

	return nil
}

// SendNotification sends notifications to specified users. Database and Redis
// work is batched, so the cost is a constant number of round trips per call
// rather than several per user and per device token.
func (h *NotificationHandler) SendNotification(ctx context.Context, req NotificationRequest) error {
	if len(req.UserIDs) == 0 {
		return fmt.Errorf("no user IDs provided")
	}

	userTokenMap, err := h.getDeviceTokensForUsers(ctx, req.UserIDs)
	if err != nil {
		h.Deps.Logger.PrintError(err, map[string]string{
			"action": "get_user_device_tokens",
		})
	}

	allTokens := make([]string, 0)
	tokenOwner := make(map[string]string) // token -> user_id
	for _, userID := range req.UserIDs {
		for _, token := range userTokenMap[userID] {
			allTokens = append(allTokens, token)
			tokenOwner[token] = userID
		}
	}

	if len(allTokens) == 0 {
		h.Deps.Logger.PrintInfo("No device tokens found for notification", map[string]string{
			"user_count": strconv.Itoa(len(req.UserIDs)),
			"title":      req.Title,
		})
		return nil
	}

	// Create one notification record per user that has a device.
	var dataJSON []byte
	if req.CustomData != nil {
		dataJSON, _ = json.Marshal(req.CustomData)
	}
	notificationIDs := make(map[string]string) // user_id -> notification_id
	bulk := db.CreateNotificationsBulkParams{
		Title:            req.Title,
		Body:             req.Body,
		Data:             dataJSON,
		NotificationType: req.NotificationType,
		ReferenceID:      pgTextFromString(req.ReferenceID),
	}
	for _, userID := range req.UserIDs {
		if len(userTokenMap[userID]) == 0 {
			continue
		}
		if _, done := notificationIDs[userID]; done {
			continue
		}
		notificationID, err := helpers.GenerateULID()
		if err != nil {
			continue
		}
		notificationIDs[userID] = notificationID.String()
		bulk.Ids = append(bulk.Ids, notificationID.String())
		bulk.UserIds = append(bulk.UserIds, userID)
	}
	if err := h.Deps.Store.CreateNotificationsBulk(ctx, bulk); err != nil {
		h.Deps.Logger.PrintError(err, map[string]string{
			"user_count": strconv.Itoa(len(bulk.UserIds)),
			"action":     "create_notification_records",
		})
		notificationIDs = map[string]string{}
	}

	// Prepare FCM payload
	fcmPayload := fcm.NotificationPayload{
		Title:            req.Title,
		Body:             req.Body,
		Data:             req.Data,
		NotificationType: req.NotificationType,
		ReferenceID:      req.ReferenceID,
		CustomData:       req.CustomData,
	}

	// Send FCM notifications if service is available
	if h.Deps.FCMService == nil {
		h.Deps.Logger.PrintWarn("FCM service not available - notifications saved to database only", map[string]string{
			"notification_count": strconv.Itoa(len(notificationIDs)),
			"title":              req.Title,
		})
		return nil
	}

	log.Printf("Sending FCM notifications to %d users", len(req.UserIDs))

	results, err := h.Deps.FCMService.SendToTokens(ctx, allTokens, fcmPayload)
	if err != nil {
		return fmt.Errorf("failed to send FCM notifications: %w", err)
	}

	// Collect delivery outcomes, then write them in a few batched statements.
	var (
		logs          db.CreateDeliveryLogsBulkParams
		sentIDs       []string
		sentSeen      = make(map[string]bool)
		successTokens []string
		invalidTokens []string
	)
	for token, result := range results {
		notificationID, hasNotification := notificationIDs[tokenOwner[token]]

		status := db.NotificationDeliveryStatusSent
		fcmMessageID, errorMessage := result.MessageID, ""
		if result.Success {
			successTokens = append(successTokens, token)
			if hasNotification && !sentSeen[notificationID] {
				sentSeen[notificationID] = true
				sentIDs = append(sentIDs, notificationID)
			}
		} else {
			status = db.NotificationDeliveryStatusFailed
			fcmMessageID, errorMessage = "", result.ErrorMessage
			if isInvalidTokenError(result.ErrorMessage) {
				status = db.NotificationDeliveryStatusInvalidToken
				invalidTokens = append(invalidTokens, token)
			}
		}

		if !hasNotification {
			continue
		}
		logID, _ := helpers.GenerateULID()
		logs.Ids = append(logs.Ids, logID.String())
		logs.NotificationIds = append(logs.NotificationIds, notificationID)
		logs.DeviceTokens = append(logs.DeviceTokens, token)
		logs.FcmMessageIds = append(logs.FcmMessageIds, fcmMessageID)
		logs.Statuses = append(logs.Statuses, string(status))
		logs.ErrorMessages = append(logs.ErrorMessages, errorMessage)
	}

	if len(sentIDs) > 0 {
		if err := h.Deps.Store.MarkNotificationsSent(ctx, sentIDs); err != nil {
			h.Deps.Logger.PrintError(err, map[string]string{"action": "mark_notifications_sent"})
		}
	}
	if len(logs.Ids) > 0 {
		if err := h.Deps.Store.CreateDeliveryLogsBulk(ctx, logs); err != nil {
			h.Deps.Logger.PrintError(err, map[string]string{"action": "create_delivery_logs"})
		}
	}
	if len(invalidTokens) > 0 {
		// One statement for every token FCM rejected, instead of a goroutine
		// and a lookup + update per token.
		owners, err := h.Deps.Store.DeactivateDeviceTokens(ctx, invalidTokens)
		if err != nil {
			h.Deps.Logger.PrintError(err, map[string]string{"action": "deactivate_invalid_tokens"})
		}
		seen := make(map[string]bool, len(owners))
		for _, userID := range owners {
			if seen[userID] {
				continue
			}
			seen[userID] = true
			if err := h.invalidateUserDeviceCache(ctx, userID); err != nil {
				h.Deps.Logger.PrintError(err, map[string]string{"action": "invalidate_device_cache", "user_id": userID})
			}
		}
	}
	if len(successTokens) > 0 {
		if err := h.Deps.Store.UpdateDevicesLastUsed(ctx, successTokens); err != nil {
			h.Deps.Logger.PrintError(err, map[string]string{"action": "update_devices_last_used"})
		}
		if err := h.updateActiveTokenCaches(ctx, successTokens); err != nil {
			h.Deps.Logger.PrintError(err, map[string]string{"action": "update_active_token_cache"})
		}
	}

	h.Deps.Logger.PrintInfo("Notification batch sent", map[string]string{
		"user_count":    strconv.Itoa(len(req.UserIDs)),
		"token_count":   strconv.Itoa(len(allTokens)),
		"success_count": strconv.Itoa(countSuccessfulResults(results)),
		"title":         req.Title,
	})

	return nil
}

// SendChatNotification sends a chat notification to a specific user
func (h *NotificationHandler) SendChatNotification(ctx context.Context, recipientID, senderName, senderID, message string, chatID string) error {
	return h.SendNotification(ctx, NotificationRequest{
		UserIDs:          []string{recipientID},
		Title:            fmt.Sprintf("New message from %s", senderName),
		Body:             message,
		NotificationType: "chat",
		ReferenceID:      chatID,
		Data: map[string]string{
			"chat_id":      chatID,
			"sender_name":  senderName,
			"sender_id":    senderID,
			"recipient_id": recipientID,
		},
	})
}

// SendPostNotification sends post notifications to followers and nearby users
func (h *NotificationHandler) SendPostNotification(ctx context.Context, postID, authorID, authorName string, latitude, longitude float64) error {

	// Get follower count first
	followerCount, err := h.Deps.Store.GetFollowerCountByUserID(ctx, authorID)
	if err != nil {
		return fmt.Errorf("failed to get follower count: %w", err)
	}

	var followerIDs []string

	// For large follower counts, process in database-level batches using cursor pagination
	if followerCount > MaxFollowersWarningThreshold {
		h.Deps.Logger.PrintInfo("Processing large follower list in database batches", map[string]string{
			"author_id":      authorID,
			"follower_count": fmt.Sprintf("%d", followerCount),
			"batch_size":     fmt.Sprintf("%d", CleanupBatchSize),
		})

		// Process followers in chunks directly from database using cursor pagination
		var cursor string // Start with empty cursor
		for {
			batch, err := h.Deps.Store.GetFollowerIDsByUserID(ctx, db.GetFollowerIDsByUserIDParams{
				FollowedID: authorID,
				Limit:      int32(CleanupBatchSize),
				Cursor:     cursor,
			})
			if err != nil {
				h.Deps.Logger.PrintError(err, map[string]string{
					"author_id": authorID,
					"cursor":    cursor,
					"action":    "get_followers_batch",
				})
				break
			}

			if len(batch) == 0 {
				break // No more results
			}

			// Extract user IDs and update cursor
			for _, row := range batch {
				followerIDs = append(followerIDs, row.UserID)
			}

			// Update cursor to the last row's cursor for next iteration
			cursor = batch[len(batch)-1].Cursor

			// If we got less than batch size, we're done
			if len(batch) < int(CleanupBatchSize) {
				break
			}
		}
	} else {
		// For smaller counts, use the simple query with cursor pagination
		followers, err := h.Deps.Store.GetFollowerIDsByUserID(ctx, db.GetFollowerIDsByUserIDParams{
			FollowedID: authorID,
			Limit:      int32(followerCount), // Get all at once for small counts
			Cursor:     "",                   // Empty cursor for first page
		})
		if err != nil {
			return fmt.Errorf("failed to get followers: %w", err)
		}

		// Extract user IDs from the row results
		followerIDs = make([]string, len(followers))
		for i, row := range followers {
			followerIDs[i] = row.UserID
		}
	}

	// Get nearby users (within 10km radius) using cursor pagination
	nearbyUsers, err := h.Deps.Store.GetNearbyUserIDsNotification(ctx, db.GetNearbyUserIDsNotificationParams{
		Limit:     1000, // Use a reasonable limit for nearby users
		HostID:    authorID,
		Longitude: longitude,
		Latitude:  latitude,
		Cursor:    "", // Empty cursor for first page
	})
	if err != nil {
		h.Deps.Logger.PrintError(err, map[string]string{
			"author_id": authorID,
			"action":    "get_nearby_users",
		})
	}

	// nearbyUsers is already []string, so we can use it directly
	nearbyUserIDs := nearbyUsers

	// Combine and deduplicate user IDs
	allUserIDs := append(followerIDs, nearbyUserIDs...)
	uniqueUserIDs := removeDuplicates(allUserIDs)

	log.Println("Total unique users to notify for postID", postID, ":", len(uniqueUserIDs))
	if len(uniqueUserIDs) == 0 {
		return nil
	}

	// For very large user lists, split into batches to avoid overwhelming FCM
	if len(uniqueUserIDs) > MaxNotificationBatchSize {
		return h.sendNotificationInBatches(ctx, NotificationRequest{
			UserIDs:          uniqueUserIDs,
			Title:            fmt.Sprintf("%s created a post alert", authorName),
			Body:             "Check out this alert near you!",
			NotificationType: "post",
			ReferenceID:      postID,
			Data: map[string]string{
				"post_id":     postID,
				"author_id":   authorID,
				"author_name": authorName,
			},
		}, MaxNotificationBatchSize)
	}

	log.Printf("Sending post notification to %d users for postID: %s", len(uniqueUserIDs), postID)
	return h.SendNotification(ctx, NotificationRequest{
		UserIDs:          uniqueUserIDs,
		Title:            fmt.Sprintf("%s created a post alert", authorName),
		Body:             "Check out this alert near you!",
		NotificationType: "post",
		ReferenceID:      postID,
		Data: map[string]string{
			"post_id":     postID,
			"author_id":   authorID,
			"author_name": authorName,
		},
	})
}

// CleanupInactiveDevices removes old inactive device tokens
func (h *NotificationHandler) CleanupInactiveDevices(ctx context.Context) error {
	threshold := time.Now().Add(-InactiveDeviceThreshold)

	// First, mark old devices as inactive
	err := h.Deps.Store.CleanupOldDevices(ctx, threshold)
	if err != nil {
		return fmt.Errorf("failed to mark old devices as inactive: %w", err)
	}

	// Then, delete very old inactive devices
	deleteThreshold := time.Now().Add(-2 * InactiveDeviceThreshold) // Delete after 180 days
	err = h.Deps.Store.CleanupInactiveDevices(ctx, deleteThreshold)
	if err != nil {
		return fmt.Errorf("failed to delete inactive devices: %w", err)
	}

	h.Deps.Logger.PrintInfo("Device cleanup completed", map[string]string{
		"threshold": threshold.Format(time.RFC3339),
	})

	return nil
}

// DeactivateUserDevices deactivates all devices for a specific user (e.g., on logout)
func (h *NotificationHandler) DeactivateUserDevices(ctx context.Context, userID string) error {
	// Get all active devices for the user
	devices, err := h.getUserDevicesFromDB(ctx, userID)
	if err != nil {
		return fmt.Errorf("failed to get user devices: %w", err)
	}

	if len(devices) == 0 {
		return nil // No devices to deactivate
	}

	// Deactivate all devices in the database
	err = h.Deps.Store.DeactivateUserDevices(ctx, userID)
	if err != nil {
		return fmt.Errorf("failed to deactivate user devices: %w", err)
	}

	// Invalidate user device cache
	err = h.invalidateUserDeviceCache(ctx, userID)
	if err != nil {
		h.Deps.Logger.PrintError(err, map[string]string{
			"user_id": userID,
			"action":  "invalidate_user_device_cache_on_logout",
		})
	}

	// Remove all device tokens from active cache
	for _, device := range devices {
		err = h.removeActiveTokenCache(ctx, device.DeviceToken)
		if err != nil {
			h.Deps.Logger.PrintError(err, map[string]string{
				"device_token": device.DeviceToken,
				"user_id":      userID,
				"action":       "remove_active_cache_on_logout",
			})
		}
	}

	h.Deps.Logger.PrintInfo("User devices deactivated on logout", map[string]string{
		"user_id":      userID,
		"device_count": fmt.Sprintf("%d", len(devices)),
	})

	return nil
}

// sendNotificationInBatches sends notifications in smaller batches to handle large user lists
func (h *NotificationHandler) sendNotificationInBatches(ctx context.Context, req NotificationRequest, batchSize int) error {
	totalUsers := len(req.UserIDs)
	h.Deps.Logger.PrintInfo("Sending notifications in batches", map[string]string{
		"total_users": fmt.Sprintf("%d", totalUsers),
		"batch_size":  fmt.Sprintf("%d", batchSize),
		"title":       req.Title,
	})

	var errors []error
	successCount := 0

	for i := 0; i < totalUsers; i += batchSize {
		end := i + batchSize
		if end > totalUsers {
			end = totalUsers
		}

		batchReq := NotificationRequest{
			UserIDs:          req.UserIDs[i:end],
			Title:            req.Title,
			Body:             req.Body,
			NotificationType: req.NotificationType,
			ReferenceID:      req.ReferenceID,
			Data:             req.Data,
			CustomData:       req.CustomData,
		}

		err := h.SendNotification(ctx, batchReq)
		if err != nil {
			h.Deps.Logger.PrintError(err, map[string]string{
				"batch_start": fmt.Sprintf("%d", i),
				"batch_end":   fmt.Sprintf("%d", end),
				"action":      "send_notification_batch",
			})
			errors = append(errors, err)
		} else {
			successCount += len(batchReq.UserIDs)
		}

		// Small delay between batches to avoid rate limiting
		if end < totalUsers {
			time.Sleep(time.Duration(BatchDelayMs) * time.Millisecond)
		}
	}

	h.Deps.Logger.PrintInfo("Batch notification sending completed", map[string]string{
		"total_users":    fmt.Sprintf("%d", totalUsers),
		"success_count":  fmt.Sprintf("%d", successCount),
		"failed_batches": fmt.Sprintf("%d", len(errors)),
	})

	// Return the first error if any batches failed
	if len(errors) > 0 {
		return fmt.Errorf("failed to send %d out of %d notification batches: %v", len(errors), (totalUsers+batchSize-1)/batchSize, errors[0])
	}

	return nil
}

// Helper methods for caching

// getDeviceTokensForUsers returns active device tokens per user, using one
// Redis MGET for cached users and one database query for the rest.
func (h *NotificationHandler) getDeviceTokensForUsers(ctx context.Context, userIDs []string) (map[string][]string, error) {
	result := make(map[string][]string, len(userIDs))
	redisClient := h.Deps.RedisClient.Client

	keys := make([]string, len(userIDs))
	for i, userID := range userIDs {
		keys[i] = DeviceTokensCachePrefix + userID
	}

	var misses []string
	cached, err := redisClient.MGet(ctx, keys...).Result()
	if err != nil {
		misses = userIDs
	} else {
		for i, value := range cached {
			var tokens []string
			if str, ok := value.(string); ok && json.Unmarshal([]byte(str), &tokens) == nil {
				result[userIDs[i]] = tokens
				continue
			}
			misses = append(misses, userIDs[i])
		}
	}
	if len(misses) == 0 {
		return result, nil
	}

	devices, err := h.Deps.Store.GetActiveDevicesByUserIDs(ctx, misses)
	if err != nil {
		return result, err
	}
	fromDB := make(map[string][]string, len(misses))
	for _, device := range devices {
		fromDB[device.UserID] = append(fromDB[device.UserID], device.DeviceToken)
	}

	// Cache every miss, including users with no devices, as before.
	pipe := redisClient.Pipeline()
	for _, userID := range misses {
		tokens := fromDB[userID]
		if tokens == nil {
			tokens = []string{}
		}
		result[userID] = tokens
		tokensJSON, _ := json.Marshal(tokens)
		pipe.Set(ctx, DeviceTokensCachePrefix+userID, tokensJSON, DeviceTokensCacheTTL)
	}
	_, _ = pipe.Exec(ctx)

	return result, nil
}

func (h *NotificationHandler) invalidateUserDeviceCache(ctx context.Context, userID string) error {
	cacheKey := DeviceTokensCachePrefix + userID
	return h.Deps.RedisClient.Client.Del(ctx, cacheKey).Err()
}

func (h *NotificationHandler) updateActiveTokenCache(ctx context.Context, token string) error {
	cacheKey := ActiveTokensCachePrefix + token
	timestamp := time.Now().Unix()
	return h.Deps.RedisClient.Client.Set(ctx, cacheKey, timestamp, ActiveTokensCacheTTL).Err()
}

func (h *NotificationHandler) updateActiveTokenCaches(ctx context.Context, tokens []string) error {
	timestamp := time.Now().Unix()
	pipe := h.Deps.RedisClient.Client.Pipeline()
	for _, token := range tokens {
		pipe.Set(ctx, ActiveTokensCachePrefix+token, timestamp, ActiveTokensCacheTTL)
	}
	_, err := pipe.Exec(ctx)
	return err
}

func (h *NotificationHandler) removeActiveTokenCache(ctx context.Context, token string) error {
	cacheKey := ActiveTokensCachePrefix + token
	return h.Deps.RedisClient.Client.Del(ctx, cacheKey).Err()
}

func (h *NotificationHandler) getDevicesByToken(ctx context.Context, token string) ([]db.UserDevice, error) {
	// This is a simplified version - in production you might want to add an index
	// or modify the query to get device by token
	return []db.UserDevice{}, nil
}

func (h *NotificationHandler) getUserDevicesFromDB(ctx context.Context, userID string) ([]db.UserDevice, error) {
	devices, err := h.Deps.Store.GetActiveDevicesByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}

	return devices, nil
}

// Helper functions

func pgTextFromString(s string) pgtype.Text {
	if s == "" {
		return pgtype.Text{Valid: false}
	}
	return pgtype.Text{String: s, Valid: true}
}

func isInvalidTokenError(errorMsg string) bool {
	invalidTokenKeywords := []string{
		"invalid-registration-token",
		"registration-token-not-registered",
		"invalid-argument",
		"unregistered",
	}

	for _, keyword := range invalidTokenKeywords {
		if len(errorMsg) > 0 && contains(errorMsg, keyword) {
			return true
		}
	}
	return false
}

func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(s) > len(substr) && (s[:len(substr)] == substr || s[len(s)-len(substr):] == substr || contains(s[1:len(s)-1], substr)))
}

func countSuccessfulResults(results map[string]*fcm.SendResult) int {
	count := 0
	for _, result := range results {
		if result.Success {
			count++
		}
	}
	return count
}

func removeDuplicates(slice []string) []string {
	keys := make(map[string]bool)
	result := []string{}

	for _, item := range slice {
		if !keys[item] {
			keys[item] = true
			result = append(result, item)
		}
	}

	return result
}
