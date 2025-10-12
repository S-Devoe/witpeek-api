package redisx

import "fmt"

const UserProfileKeyPrefix = "user:profile:"

func UserProfileKey(userID string) string {
	return UserProfileKeyPrefix + userID
}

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
