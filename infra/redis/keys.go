package redisx

import "fmt"

const UserProfileKeyPrefix = "user:profile:"

func UserProfileKey(userID string) string {
	return UserProfileKeyPrefix + userID
}

// UserProfileViewerKey returns a cache key for a user profile as seen by a specific viewer
// This includes viewer-specific data like IsFollowing
func UserProfileViewerKey(userID, viewerID string) string {
	return fmt.Sprintf("user:profile:%s:viewer:%s", userID, viewerID)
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

// livestreams
const LiveUsersCacheKey = "livestream:live_users:v1"
