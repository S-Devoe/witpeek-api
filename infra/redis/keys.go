package redis

const UserProfileKeyPrefix = "user:profile:"

func UserProfileKey(userID string) string {
	return UserProfileKeyPrefix + userID
}
