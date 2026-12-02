package redisx

import (
	"context"
	"fmt"

	"github.com/redis/go-redis/v9"
)

// InvalidatePatternKeys deletes all keys matching the given pattern using SCAN.
func InvalidatePatternKeys(ctx context.Context, client *redis.Client, pattern string) {
	if client == nil {
		return
	}
	var cursor uint64
	for {
		keys, nextCursor, err := client.Scan(ctx, cursor, pattern, 100).Result()
		if err != nil {
			break
		}
		if len(keys) > 0 {
			client.Del(ctx, keys...)
		}
		cursor = nextCursor
		if cursor == 0 {
			break
		}
	}
}

const UserProfileKeyPrefix = "user:profile:"

func UserProfileKey(userID string) string {
	return UserProfileKeyPrefix + userID
}

// UserProfileViewerKey returns a cache key for a user profile as seen by a specific viewer
// This includes viewer-specific data like IsFollowing
// The ":v2" suffix marks the OtherUserProfileResponse format (with shared
// medical info); entries in the old format are simply never read again.
func UserProfileViewerKey(userID, viewerID string) string {
	return fmt.Sprintf("user:profile:%s:viewer:%s:v2", userID, viewerID)
}

// UserProfileViewerPattern returns a pattern to match all viewer-specific cache keys for a user
// Used for invalidating all cached profiles when user updates their profile
func UserProfileViewerPattern(userID string) string {
	return fmt.Sprintf("user:profile:%s:viewer:*", userID)
}

// posts
func PostLikeKey(postID string) string {
	return fmt.Sprintf("post:{%s}:likes:set", postID)
}

func PostMetricsKey(postID string) string {
	return fmt.Sprintf("post:{%s}:metrics", postID)
}

func PostViewedKeyByUser(userID, postID string) string {
	return fmt.Sprintf("post:{%s}:viewed:%s", postID, userID)
}

func PostViewHLLKey(postID string) string {
	return fmt.Sprintf("post:{%s}:views:hll", postID)
}

// comments
func CreatePostCommentKey(postID, commentID string) string {
	return fmt.Sprintf("post:{%s}:comments:{%s}:list", postID, commentID)
}

func CommentsMetricKey(commentID string) string {
	return fmt.Sprintf("comments:{%s}:metrics", commentID)
}

func CommentKey(commentID string) string {
	return fmt.Sprintf("comment:{%s}", commentID)
}

func CommentLikesKey(commentID string) string {
	return fmt.Sprintf("comment:{%s}:likes:set", commentID)
}

// alert settings
func AlertSettingsKey(userID string) string {
	return fmt.Sprintf("alert_settings:%s", userID)
}

// livestreams
const LiveUsersCacheKey = "livestream:live_users:v1"

// account deletion

// DeletedUserKey marks an account as deleted so access tokens issued before the
// deletion are rejected until they expire. Set with a TTL of at least the
// access-token lifetime.
func DeletedUserKey(userID string) string {
	return "user:deleted:" + userID
}

// IsUserDeleted reports whether the account carries the deleted marker. It
// fails open on Redis errors: refresh tokens are revoked at deletion, so a
// stale access token can live at most one access-token TTL.
func IsUserDeleted(ctx context.Context, client *redis.Client, userID string) bool {
	if client == nil || userID == "" {
		return false
	}
	n, err := client.Exists(ctx, DeletedUserKey(userID)).Result()
	return err == nil && n > 0
}

// PendingEmailChangeKey holds the new email a user asked to switch to until
// they confirm it with the OTP sent to that address.
func PendingEmailChangeKey(userID string) string {
	return "user:email_change:" + userID
}
