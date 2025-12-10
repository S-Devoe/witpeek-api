package livestream

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

const (
	// UserLiveStatusPrefix is the Redis key prefix for user live status
	UserLiveStatusPrefix = "user:live:"
	// UserLiveStatusTTL is the default TTL for live status (2 days as safety)
	UserLiveStatusTTL = 48 * time.Hour
)

// UserLiveStatusKey generates the Redis key for a user's live status
func UserLiveStatusKey(userID string) string {
	return fmt.Sprintf("%s%s", UserLiveStatusPrefix, userID)
}

// SetUserLiveStatus sets the user's live status in Redis
// Returns the stream ID that the user is hosting
func SetUserLiveStatus(ctx context.Context, redisClient *redis.Client, userID, streamID string) error {
	if redisClient == nil {
		return nil
	}

	key := UserLiveStatusKey(userID)
	return redisClient.Set(ctx, key, streamID, UserLiveStatusTTL).Err()
}

// RemoveUserLiveStatus removes the user's live status from Redis
func RemoveUserLiveStatus(ctx context.Context, redisClient *redis.Client, userID string) error {
	if redisClient == nil {
		return nil
	}

	key := UserLiveStatusKey(userID)
	return redisClient.Del(ctx, key).Err()
}

// GetUserLiveStatus gets the user's live status from Redis
// Returns the stream ID if live, empty string if not live
func GetUserLiveStatus(ctx context.Context, redisClient *redis.Client, userID string) (string, bool, error) {
	if redisClient == nil {
		return "", false, nil
	}

	key := UserLiveStatusKey(userID)
	streamID, err := redisClient.Get(ctx, key).Result()
	if err == redis.Nil {
		return "", false, nil // Not live
	}
	if err != nil {
		return "", false, err
	}

	return streamID, true, nil
}

// GetUsersLiveStatus gets the live status for multiple users
// Returns a map of userID -> streamID for users who are live
func GetUsersLiveStatus(ctx context.Context, redisClient *redis.Client, userIDs []string) (map[string]string, error) {
	if redisClient == nil {
		return make(map[string]string), nil
	}

	if len(userIDs) == 0 {
		return make(map[string]string), nil
	}

	// Build keys for all users
	keys := make([]string, len(userIDs))
	for i, userID := range userIDs {
		keys[i] = UserLiveStatusKey(userID)
	}

	// Use MGET for efficient batch retrieval
	results, err := redisClient.MGet(ctx, keys...).Result()
	if err != nil {
		return nil, err
	}

	liveUsers := make(map[string]string)
	for i, result := range results {
		if result != nil {
			if streamID, ok := result.(string); ok && streamID != "" {
				liveUsers[userIDs[i]] = streamID
			}
		}
	}

	return liveUsers, nil
}

// IsUserLive checks if a specific user is currently live
func IsUserLive(ctx context.Context, redisClient *redis.Client, userID string) (bool, error) {
	_, isLive, err := GetUserLiveStatus(ctx, redisClient, userID)
	return isLive, err
}
