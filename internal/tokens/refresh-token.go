package tokens

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/witpeek/helpers"
	"github.com/witpeek/helpers/constants"
	redisx "github.com/witpeek/infra/redis"
)

const (
	// key prefixes for storing tokens in Redis
	refreshTokenPrefix     = "refresh_token:"      // refresh_token:{token} -> RefreshToken
	userRefreshTokenPrefix = "user_refresh_token:" // user_refresh_token:{userID} -> set of tokens
)

var (
	ErrRefreshTokenNotFound = errors.New("refresh token not found")
	ErrRefreshTokenExpired  = errors.New("refresh token has expired")
	ErrRefreshTokenRevoked  = errors.New("refresh token has been revoked")
)

type RefreshToken struct {
	ID        string    `json:"id"`
	UserID    string    `json:"userID"`
	Token     string    `json:"token"`
	Revoked   bool      `json:"revoked"`
	ExpiresAt time.Time `json:"expiresAt"`
	CreatedAt time.Time `json:"createdAt"`
}

// getTokenKey returns the Redis key for a specific token
func getTokenKey(token string) string {
	return fmt.Sprintf("%s%s", refreshTokenPrefix, token)
}

// getUserTokensKey returns the Redis key for user's token set
func getUserTokensKey(userID string) string {
	return fmt.Sprintf("%s%s", userRefreshTokenPrefix, userID)
}

// CreateRefreshToken creates a new refresh token in Redis
func CreateRefreshToken(redisClient *redisx.RedisClient, userID string, ttl time.Duration) (*RefreshToken, error) {
	ulid, err := helpers.GenerateULID()
	if err != nil {
		return nil, err
	}

	tokenID, err := helpers.GenerateULID()
	if err != nil {
		return nil, err
	}

	now := time.Now()

	token := &RefreshToken{
		ID:        ulid.String(),
		UserID:    userID,
		Token:     tokenID.String(),
		Revoked:   false,
		ExpiresAt: now.Add(ttl),
		CreatedAt: now,
	}

	ctx, cancel := context.WithTimeout(context.Background(), constants.DefaultContextTimeout)
	defer cancel()

	jsonData, err := json.Marshal(token)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal refresh token: %w", err)
	}

	pipeline := redisClient.Client.TxPipeline()

	tokenKey := getTokenKey(token.Token)
	pipeline.Set(ctx, tokenKey, jsonData, ttl)

	userTokenKey := getUserTokensKey(userID)
	pipeline.SAdd(ctx, userTokenKey, token.Token)
	pipeline.Expire(ctx, userTokenKey, ttl+24*time.Hour) // keep user token set a bit longer

	if _, err := pipeline.Exec(ctx); err != nil {
		return nil, fmt.Errorf("failed to execute Redis pipeline: %w", err)
	}

	return token, nil

}

func DeleteRefreshTokenByTokenID(redisClient *redisx.RedisClient, tokenID string) error {
	ctx, cancel := context.WithTimeout(context.Background(), constants.DefaultContextTimeout)
	defer cancel()

	tokenKey := getTokenKey(tokenID)

	jsonData, err := redisClient.Client.Get(ctx, tokenKey).Bytes()
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return nil // Token doesn't exist, consider it delete
		}
		return fmt.Errorf("failed to get refresh token for deletion: %w", err)
	}

	var token RefreshToken
	if err := json.Unmarshal(jsonData, &token); err != nil {
		return fmt.Errorf("failed to unmarshal refresh token: %w", err)
	}

	pipeline := redisClient.Client.TxPipeline()
	pipeline.Del(ctx, tokenKey)
	pipeline.SRem(ctx, getUserTokensKey(token.UserID), tokenID)

	if _, err := pipeline.Exec(ctx); err != nil {
		return fmt.Errorf("failed to delete refresh token: %w", err)
	}

	return nil
}

// GetRefreshTokenByID retrieves a refresh token from Redis
func GetRefreshTokenByID(redisClient *redisx.RedisClient, tokenID string, userID string) (*RefreshToken, error) {
	ctx, cancel := context.WithTimeout(context.Background(), constants.DefaultContextTimeout)
	defer cancel()

	tokenKey := getTokenKey(tokenID)

	jsonData, err := redisClient.Client.Get(ctx, tokenKey).Bytes()
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return nil, ErrRefreshTokenNotFound
		}
		return nil, fmt.Errorf("failed to get refresh token: %w", err)
	}

	var token RefreshToken
	if err := json.Unmarshal(jsonData, &token); err != nil {
		return nil, fmt.Errorf("failed to unmarshal refresh token: %w", err)
	}

	// Validate token belongs to user
	if token.UserID != userID {
		return nil, ErrRefreshTokenNotFound
	}

	// Check if revoked
	if token.Revoked {
		return nil, ErrRefreshTokenRevoked
	}

	// Check if expired (belt and suspenders - Redis TTL should handle this)
	if time.Now().After(token.ExpiresAt) {
		return nil, ErrRefreshTokenExpired
	}

	return &token, nil

}

// RevokeRefreshToken marks a refresh token as revoked
func RevokeRefreshToken(redisClient *redisx.RedisClient, tokenID string) error {
	ctx, cancel := context.WithTimeout(context.Background(), constants.DefaultContextTimeout)
	defer cancel()

	tokenKey := getTokenKey(tokenID)

	// Get current token data
	jsonData, err := redisClient.Client.Get(ctx, tokenKey).Bytes()
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return ErrRefreshTokenNotFound
		}
		return fmt.Errorf("failed to get refresh token for revocation: %w", err)
	}

	var token RefreshToken
	if err := json.Unmarshal(jsonData, &token); err != nil {
		return fmt.Errorf("failed to unmarshal refresh token: %w", err)
	}

	// Mark as revoked
	token.Revoked = true

	// Calculate remaining TTL
	ttl := time.Until(token.ExpiresAt)
	if ttl <= 0 {
		// Token already expired, just delete it
		return DeleteRefreshTokenByTokenID(redisClient, tokenID)
	}

	// Update with revoked status
	updatedData, err := json.Marshal(token)
	if err != nil {
		return fmt.Errorf("failed to marshal revoked token: %w", err)
	}

	if err := redisClient.Client.Set(ctx, tokenKey, updatedData, ttl).Err(); err != nil {
		return fmt.Errorf("failed to update revoked token: %w", err)
	}

	return nil
}

// RevokeAllRefreshTokensForUser revokes all refresh tokens for a user
func RevokeAllRefreshTokensForUser(redisClient *redisx.RedisClient, userID string) error {
	ctx, cancel := context.WithTimeout(context.Background(), constants.DefaultContextTimeout)
	defer cancel()

	userTokensKey := getUserTokensKey(userID)

	// Get all tokens for this user
	tokenIds, err := redisClient.Client.SMembers(ctx, userTokensKey).Result()
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return nil // No tokens to revoke
		}
		return fmt.Errorf("failed to get user tokens: %w", err)
	}

	if len(tokenIds) == 0 {
		return nil
	}

	// Delete all tokens in a pipeline
	pipe := redisClient.Client.Pipeline()
	for _, tokenId := range tokenIds {
		pipe.Del(ctx, getTokenKey(tokenId))
	}
	pipe.Del(ctx, userTokensKey)

	if _, err := pipe.Exec(ctx); err != nil {
		return fmt.Errorf("failed to revoke all user tokens: %w", err)
	}

	return nil
}

// ConsumeRefreshToken atomically takes a refresh token out of Redis (GETDEL)
// and validates it. Only one caller can ever consume a given token, so
// concurrent refreshes with the same token can't both mint new tokens.
func ConsumeRefreshToken(redisClient *redisx.RedisClient, tokenID string, userID string) (*RefreshToken, error) {
	ctx, cancel := context.WithTimeout(context.Background(), constants.DefaultContextTimeout)
	defer cancel()

	jsonData, err := redisClient.Client.GetDel(ctx, getTokenKey(tokenID)).Bytes()
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return nil, ErrRefreshTokenNotFound
		}
		return nil, fmt.Errorf("failed to consume refresh token: %w", err)
	}

	var token RefreshToken
	if err := json.Unmarshal(jsonData, &token); err != nil {
		return nil, fmt.Errorf("failed to unmarshal refresh token: %w", err)
	}
	redisClient.Client.SRem(ctx, getUserTokensKey(token.UserID), tokenID)

	if token.UserID != userID {
		return nil, ErrRefreshTokenNotFound
	}
	if token.Revoked {
		return nil, ErrRefreshTokenRevoked
	}
	if time.Now().After(token.ExpiresAt) {
		return nil, ErrRefreshTokenExpired
	}
	return &token, nil
}
