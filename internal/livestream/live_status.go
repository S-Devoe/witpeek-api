package livestream

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
	db "github.com/witpeek/internal/db/sqlc"
)

const (
	// UserLiveStatusPrefix is the Redis key prefix for user live status
	UserLiveStatusPrefix = "user:live:"
	// UserLiveStatusTTL is the default TTL for live status (2 days as safety)
	UserLiveStatusTTL = 48 * time.Hour
	// privateLivePrefix marks the stored stream ID of a private alert, which
	// only the host's trusted contacts may see.
	privateLivePrefix = "private:"
)

// UserLiveStatusKey generates the Redis key for a user's live status
func UserLiveStatusKey(userID string) string {
	return fmt.Sprintf("%s%s", UserLiveStatusPrefix, userID)
}

// SetUserLiveStatus records that the user is hosting streamID. Private alerts
// are stored with a marker so they are only revealed to trusted contacts.
func SetUserLiveStatus(ctx context.Context, redisClient *redis.Client, userID, streamID string, isPublic bool) error {
	if redisClient == nil {
		return nil
	}

	value := streamID
	if !isPublic {
		value = privateLivePrefix + streamID
	}
	key := UserLiveStatusKey(userID)
	return redisClient.Set(ctx, key, value, UserLiveStatusTTL).Err()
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

	return strings.TrimPrefix(streamID, privateLivePrefix), true, nil
}

// GetUsersLiveStatusForViewer returns userID -> streamID for the users who are
// live and whose alert the viewer may see: every public alert, plus private
// alerts of hosts who have the viewer as a trusted contact (or the viewer's own).
func GetUsersLiveStatusForViewer(ctx context.Context, redisClient *redis.Client, store db.Store, viewerID string, userIDs []string) (map[string]string, error) {
	raw, err := getRawUsersLiveStatus(ctx, redisClient, userIDs)
	if err != nil {
		return nil, err
	}

	visible := make(map[string]string, len(raw))
	var privateHosts []string
	for userID, value := range raw {
		if streamID, isPrivate := strings.CutPrefix(value, privateLivePrefix); isPrivate {
			if userID == viewerID {
				visible[userID] = streamID
			} else {
				privateHosts = append(privateHosts, userID)
			}
			continue
		}
		visible[userID] = value
	}

	if len(privateHosts) > 0 {
		trusting, err := store.GetHostsTrustingViewer(ctx, db.GetHostsTrustingViewerParams{
			ViewerID: viewerID,
			HostIds:  privateHosts,
		})
		if err != nil {
			// Fail closed: hide private alerts rather than leak them.
			return visible, err
		}
		for _, hostID := range trusting {
			visible[hostID] = strings.TrimPrefix(raw[hostID], privateLivePrefix)
		}
	}

	return visible, nil
}

// getRawUsersLiveStatus returns userID -> stored value (stream ID, possibly
// carrying the private marker) for users who are live.
func getRawUsersLiveStatus(ctx context.Context, redisClient *redis.Client, userIDs []string) (map[string]string, error) {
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
